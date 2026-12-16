package deploy

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const (
	DeployEnvironment = "production"
	ScriptTimeoutSecs = 300
)

var (
	safeTargetPath = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]*$`)
	safeRootFolder = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	safeRepoName   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	safeBranchName = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,100}$`)
	safeReleaseID  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
)

func stackSpec(id string) (StackSpec, bool) {
	for _, spec := range Stacks {
		if spec.ID == id {
			return spec, true
		}
	}
	return StackSpec{}, false
}

func normalizeMode(mode string) (string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "simple"
	}
	if mode != "simple" && mode != "managed" {
		return "", errors.New("deploy type must be simple or managed")
	}
	return mode, nil
}

func normalizeTargetPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "/var/www"
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if !strings.HasPrefix(raw, "/") || !safeTargetPath.MatchString(raw) || strings.Contains(raw, "..") {
		return "", errors.New("target path must be an absolute path with letters, numbers, dots, dashes, underscores or slashes")
	}
	cleaned := path.Clean(raw)
	if cleaned == "/" {
		return "", errors.New("target path cannot be the filesystem root")
	}
	return cleaned, nil
}

func normalizeRootFolder(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("enter a root folder name")
	}
	if !safeRootFolder.MatchString(raw) || raw == "." || raw == ".." {
		return "", errors.New("root folder must be a single name without slashes")
	}
	return raw, nil
}

func normalizeScript(raw, label string) (string, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("%s cannot contain null bytes", label)
	}
	if len(raw) > 50000 {
		return "", fmt.Errorf("%s is too long (limit 50,000 characters)", label)
	}
	return raw, nil
}

func normalizeHealthURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("health check URL must start with http:// or https://")
	}
	return raw, nil
}

func normalizeKeepReleases(raw int) (int, error) {
	if raw == 0 {
		raw = 5
	}
	if raw < 1 || raw > 50 {
		return 0, errors.New("keep releases must be between 1 and 50")
	}
	return raw, nil
}

func normalizeZipInput(in DeployZipInput) (DeployZipInput, error) {
	in.SourcePath = strings.TrimSpace(in.SourcePath)
	if in.SourcePath == "" {
		return in, errors.New("choose a zip file first")
	}
	mode, err := normalizeMode(in.Mode)
	if err != nil {
		return in, err
	}
	in.Mode = mode
	if _, ok := stackSpec(strings.TrimSpace(in.Stack)); !ok {
		return in, errors.New("choose a supported stack")
	}
	in.Stack = strings.TrimSpace(in.Stack)
	in.TargetPath, err = normalizeTargetPath(in.TargetPath)
	if err != nil {
		return in, err
	}
	in.RootFolder, err = normalizeRootFolder(in.RootFolder)
	if err != nil {
		return in, err
	}
	in.BeforeScript, err = normalizeScript(in.BeforeScript, "Before deploy script")
	if err != nil {
		return in, err
	}
	in.AfterScript, err = normalizeScript(in.AfterScript, "After deploy script")
	if err != nil {
		return in, err
	}
	in.HealthCheckURL, err = normalizeHealthURL(in.HealthCheckURL)
	if err != nil {
		return in, err
	}
	in.KeepReleases, err = normalizeKeepReleases(in.KeepReleases)
	if err != nil {
		return in, err
	}
	return in, nil
}

func normalizeTemplateInput(in DeployTemplateInput) (DeployTemplateInput, error) {
	var err error
	in.Stack = strings.TrimSpace(in.Stack)
	if _, ok := stackSpec(in.Stack); !ok {
		return in, errors.New("choose a supported stack")
	}
	in.Mode, err = normalizeMode(in.Mode)
	if err != nil {
		return in, err
	}
	in.Repository = strings.TrimSpace(in.Repository)
	if in.Repository != "" && !safeRepoName.MatchString(in.Repository) {
		return in, errors.New("repository must look like owner/repo")
	}
	in.Branch = strings.TrimSpace(in.Branch)
	if in.Branch == "" {
		in.Branch = "main"
	}
	if !safeBranchName.MatchString(in.Branch) || strings.HasPrefix(in.Branch, "-") || strings.Contains(in.Branch, "..") {
		return in, errors.New("branch name contains unsupported characters")
	}
	in.Trigger = strings.ToLower(strings.TrimSpace(in.Trigger))
	if in.Trigger == "" {
		in.Trigger = "push"
	}
	if in.Trigger != "push" && in.Trigger != "tag" && in.Trigger != "manual" {
		return in, errors.New("template trigger must be push, tag or manual")
	}
	in.TargetPath, err = normalizeTargetPath(in.TargetPath)
	if err != nil {
		return in, err
	}
	in.RootFolder, err = normalizeRootFolder(in.RootFolder)
	if err != nil {
		return in, err
	}
	in.BeforeScript, err = normalizeScript(in.BeforeScript, "Before deploy script")
	if err != nil {
		return in, err
	}
	in.AfterScript, err = normalizeScript(in.AfterScript, "After deploy script")
	if err != nil {
		return in, err
	}
	in.HealthCheckURL, err = normalizeHealthURL(in.HealthCheckURL)
	if err != nil {
		return in, err
	}
	in.KeepReleases, err = normalizeKeepReleases(in.KeepReleases)
	if err != nil {
		return in, err
	}
	return in, nil
}

func deployBasePath(targetPath, rootFolder string) string {
	return path.Join(targetPath, rootFolder)
}

func lockPathFor(targetPath, rootFolder string) string {
	sum := sha1.Sum([]byte(deployBasePath(targetPath, rootFolder)))
	return "/tmp/decora-deploy-" + hex.EncodeToString(sum[:6]) + ".lock"
}

func validReleaseID(release string) bool {
	return safeReleaseID.MatchString(strings.TrimSpace(release)) && !strings.Contains(release, "..")
}
