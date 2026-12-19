package deploy

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxZipSize               = 250 * 1024 * 1024
	maxZipFiles              = 50000
	maxZipUncompressed       = 1024 * 1024 * 1024
	maxZipTextRead     int64 = 512 * 1024
)

type zipArchive struct {
	reader   *zip.ReadCloser
	files    []*zip.File
	names    []string
	rootFile map[string]*zip.File
}

func normalizeZipName(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.ContainsRune(name, 0) {
		return "", errors.New("zip contains an invalid file name")
	}
	if strings.HasPrefix(name, "/") {
		return "", errors.New("zip contains an absolute path")
	}
	parts := strings.Split(name, "/")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", errors.New("zip contains a path traversal entry")
		}
		cleaned = append(cleaned, part)
	}
	if len(cleaned) == 0 {
		return "", nil
	}
	return strings.Join(cleaned, "/"), nil
}

func openZipArchive(localPath string) (*zipArchive, error) {
	info, err := os.Stat(localPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("choose a zip file, not a folder")
	}
	if info.Size() > maxZipSize {
		return nil, fmt.Errorf("zip file is larger than %d MB", maxZipSize/(1024*1024))
	}
	reader, err := zip.OpenReader(localPath)
	if err != nil {
		return nil, fmt.Errorf("open zip file: %w", err)
	}
	archive := &zipArchive{
		reader:   reader,
		rootFile: map[string]*zip.File{},
	}
	var total int64
	for _, file := range reader.File {
		name, err := normalizeZipName(file.Name)
		if err != nil {
			reader.Close()
			return nil, err
		}
		if name == "" {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			reader.Close()
			return nil, fmt.Errorf("zip contains a symbolic link: %s", name)
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if len(archive.files) >= maxZipFiles {
			reader.Close()
			return nil, fmt.Errorf("zip has more than %d files", maxZipFiles)
		}
		total += int64(file.UncompressedSize64)
		if total > maxZipUncompressed {
			reader.Close()
			return nil, errors.New("zip uncompressed size is larger than 1 GB")
		}
		file.Name = name
		archive.files = append(archive.files, file)
		archive.names = append(archive.names, name)
		archive.rootFile[name] = file
	}
	if len(archive.files) == 0 {
		reader.Close()
		return nil, errors.New("zip has no files")
	}
	return archive, nil
}

func (a *zipArchive) close() {
	if a != nil && a.reader != nil {
		_ = a.reader.Close()
	}
}

func (a *zipArchive) findByName(base string) *zip.File {
	lower := strings.ToLower(base)
	var best *zip.File
	for _, file := range a.files {
		if strings.ToLower(path.Base(file.Name)) != lower {
			continue
		}
		if best == nil || len(file.Name) < len(best.Name) {
			best = file
		}
	}
	return best
}

func (a *zipArchive) readText(file *zip.File) string {
	if file == nil {
		return ""
	}
	reader, err := file.Open()
	if err != nil {
		return ""
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxZipTextRead))
	if err != nil {
		return ""
	}
	return string(data)
}

func (a *zipArchive) content(base string) (string, bool) {
	file := a.findByName(base)
	if file == nil {
		return "", false
	}
	return a.readText(file), true
}

func (a *zipArchive) hasExt(ext string) bool {
	ext = strings.ToLower(ext)
	for _, file := range a.files {
		if strings.HasSuffix(strings.ToLower(file.Name), ext) {
			return true
		}
	}
	return false
}

func (a *zipArchive) pathContains(fragment string) bool {
	fragment = strings.ToLower(fragment)
	for _, file := range a.files {
		if strings.Contains(strings.ToLower(file.Name), fragment) {
			return true
		}
	}
	return false
}

func packageHasDependency(content, dep string) bool {
	var payload struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal([]byte(content), &payload); err != nil {
		return false
	}
	if _, ok := payload.Dependencies[dep]; ok {
		return true
	}
	_, ok := payload.DevDependencies[dep]
	return ok
}

func detectZipStack(archive *zipArchive) (string, []string) {
	var signals []string
	detected := ""
	choose := func(stack, signal string) {
		for _, existing := range signals {
			if existing == signal {
				return
			}
		}
		signals = append(signals, signal)
		if detected == "" {
			detected = stack
		}
	}
	composer, hasComposer := archive.content("composer.json")
	composerLower := strings.ToLower(composer)
	if archive.findByName("docker-compose.yml") != nil || archive.findByName("docker-compose.yaml") != nil || archive.findByName("compose.yml") != nil || archive.findByName("compose.yaml") != nil {
		choose("docker", "Found Docker Compose file")
	}
	if archive.findByName("Dockerfile") != nil {
		choose("docker", "Found Dockerfile")
	}
	if archive.findByName("artisan") != nil {
		choose("laravel", "Found artisan")
	}
	if hasComposer && strings.Contains(composerLower, "laravel/framework") {
		choose("laravel", "composer.json requires laravel/framework")
	}
	packageJSON, hasPackageJSON := archive.content("package.json")
	if hasPackageJSON && packageHasDependency(packageJSON, "next") {
		choose("nextjs", "package.json includes next")
	}
	if archive.findByName("next.config.js") != nil || archive.findByName("next.config.mjs") != nil || archive.findByName("next.config.ts") != nil {
		choose("nextjs", "Found next.config")
	}
	if archive.findByName("wp-config.php") != nil || archive.findByName("wp-load.php") != nil || archive.pathContains("wp-content/") {
		choose("wordpress", "Found WordPress files")
	}
	if archive.findByName("go.mod") != nil {
		choose("go", "Found go.mod")
	}
	if archive.findByName("Cargo.toml") != nil {
		choose("rust", "Found Cargo.toml")
	}
	gemfile, hasGemfile := archive.content("Gemfile")
	if hasGemfile && strings.Contains(strings.ToLower(gemfile), "rails") {
		choose("rails", "Found Rails Gemfile")
	}
	pom, hasPom := archive.content("pom.xml")
	if hasPom && strings.Contains(strings.ToLower(pom), "spring-boot") {
		choose("spring", "Found Spring Boot pom.xml")
	}
	gradle, hasGradle := archive.content("build.gradle")
	if hasGradle && strings.Contains(strings.ToLower(gradle), "org.springframework.boot") {
		choose("spring", "Found Spring Boot build.gradle")
	}
	gradleKts, hasGradleKts := archive.content("build.gradle.kts")
	if hasGradleKts && strings.Contains(strings.ToLower(gradleKts), "org.springframework.boot") {
		choose("spring", "Found Spring Boot build.gradle.kts")
	}
	if archive.hasExt(".csproj") || archive.hasExt(".fsproj") || archive.hasExt(".vbproj") || archive.hasExt(".sln") {
		choose("dotnet", "Found a .NET project file")
	}
	if hasPackageJSON {
		choose("node", "Found package.json")
	}
	pythonFile := archive.findByName("requirements.txt") != nil ||
		archive.findByName("pyproject.toml") != nil ||
		archive.findByName("Pipfile") != nil ||
		archive.findByName("manage.py") != nil ||
		archive.findByName("wsgi.py") != nil ||
		archive.findByName("app.py") != nil
	if pythonFile {
		choose("python", "Found Python project files")
	}
	if hasComposer || archive.hasExt(".php") {
		choose("php", "Found PHP files")
	}
	if archive.findByName("index.html") != nil || archive.hasExt(".html") {
		choose("static", "Found HTML files")
	}
	return detected, signals
}

func archiveRootFor(names []string) string {
	root := ""
	for _, name := range names {
		parts := strings.Split(name, "/")
		if len(parts) < 2 {
			return ""
		}
		if root == "" {
			root = parts[0]
		} else if parts[0] != root {
			return ""
		}
	}
	return root
}

func sanitizeFolder(name string) string {
	name = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	value := strings.Trim(b.String(), "._-")
	if len(value) > 64 {
		value = value[:64]
	}
	if value == "" {
		return "app"
	}
	first := value[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')) {
		value = "app" + value
	}
	return value
}

func ScanZip(localPath string) (DeployZipScan, error) {
	archive, err := openZipArchive(localPath)
	if err != nil {
		return DeployZipScan{}, err
	}
	defer archive.close()
	info, err := os.Stat(localPath)
	if err != nil {
		return DeployZipScan{}, err
	}
	stack, signals := detectZipStack(archive)
	scan := DeployZipScan{
		Path:            localPath,
		Name:            filepath.Base(localPath),
		Size:            info.Size(),
		FileCount:       len(archive.files),
		Stack:           stack,
		DetectedSignals: signals,
	}
	if spec, ok := stackSpec(stack); ok {
		scan.StackLabel = spec.Label
	}
	scan.ArchiveRoot = archiveRootFor(archive.names)
	if scan.ArchiveRoot != "" {
		scan.SuggestedFolder = sanitizeFolder(scan.ArchiveRoot)
	} else {
		scan.SuggestedFolder = sanitizeFolder(filepath.Base(localPath))
	}
	if hasPythonProjectFiles(archive.names) {
		applyPythonDetectionZip(&scan, archive, scan.ArchiveRoot)
	}
	return scan, nil
}

func hasPythonProjectFiles(names []string) bool {
	for _, name := range names {
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, "/requirements.txt") || lower == "requirements.txt" ||
			strings.HasSuffix(lower, "/pyproject.toml") || lower == "pyproject.toml" ||
			strings.HasSuffix(lower, "/manage.py") || lower == "manage.py" ||
			strings.HasSuffix(lower, "/app.py") || lower == "app.py" ||
			strings.HasSuffix(lower, "/main.py") || lower == "main.py" ||
			strings.HasSuffix(lower, "/wsgi.py") || lower == "wsgi.py" ||
			strings.HasSuffix(lower, "/Pipfile") || lower == "pipfile" {
			return true
		}
	}
	return false
}
