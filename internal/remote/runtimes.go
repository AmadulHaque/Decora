package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type RuntimeVersion struct {
	Version string `json:"version"`
	Source  string `json:"source"`
	Path    string `json:"path"`
	Default bool   `json:"default"`
}

type RuntimeInfo struct {
	Runtime   string           `json:"runtime"`
	Label     string           `json:"label"`
	Installed bool             `json:"installed"`
	Versions  []RuntimeVersion `json:"versions"`
	Note      string           `json:"note"`
}

type RuntimesStatus struct {
	Arch     string        `json:"arch"`
	Users    []string      `json:"users"`
	Runtimes []RuntimeInfo `json:"runtimes"`
}

type RuntimeVersionOption struct {
	Version string `json:"version"`
	Label   string `json:"label"`
	LTS     bool   `json:"lts"`
}

type InstallRuntimeInput struct {
	Runtime string `json:"runtime"`
	Version string `json:"version"`
	User    string `json:"user"`
}

var runtimeOrder = []string{"node", "bun", "go", "php"}

var runtimeLabels = map[string]string{"node": "Node.js", "bun": "Bun", "go": "Go", "php": "PHP"}

var runtimeNotes = map[string]string{
	"node": "Official Node.js builds for the server architecture, checked against the published SHA-256 checksums. The first version you install becomes the default.",
	"bun":  "Installed for the selected user with Bun's official installer.",
	"go":   "Installed with the system package manager.",
	"php":  "Installed with the system package manager.",
}

var (
	safeRuntimeVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)
	safeUnixUser       = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
	nodeMajorRe        = regexp.MustCompile(`^v?([0-9]+)\.`)
)

const runtimesStatusScript = `
printf 'ARCH\t%s\n' "$(uname -m 2>/dev/null)"
printf 'USERS\t%s\n' "$(awk -F: '$3>=1000 && $3<65534 {print $1}' /etc/passwd 2>/dev/null | paste -sd, -)"
if command -v node >/dev/null 2>&1; then
  printf 'VER\tnode\tsystem\t%s\t%s\n' "$(node -v 2>/dev/null | sed 's/^v//')" "$(command -v node)"
  printf 'DEFAULT\tnode\t%s\n' "$(node -v 2>/dev/null | sed 's/^v//')"
fi
if [ -d /usr/local/lib/nodejs ]; then
  for d in /usr/local/lib/nodejs/node-v*-linux-*; do
    [ -x "$d/bin/node" ] || continue
    v=$(basename "$d" | sed -E 's/^node-v([0-9.]+)-linux-.*/\1/')
    printf 'VER\tnode\tmanaged\t%s\t%s\n' "$v" "$d/bin/node"
  done
fi
for d in "$HOME"/.nvm/versions/node/*; do
  [ -x "$d/bin/node" ] || continue
  v=$(basename "$d"); v=${v#v}
  printf 'VER\tnode\tnvm\t%s\t%s\n' "$v" "$d/bin/node"
done
if command -v bun >/dev/null 2>&1; then
  printf 'VER\tbun\tsystem\t%s\t%s\n' "$(bun --version 2>/dev/null)" "$(command -v bun)"
  printf 'DEFAULT\tbun\t%s\n' "$(bun --version 2>/dev/null)"
fi
for d in "$HOME"/.bun/bin/bun; do
  [ -x "$d" ] || continue
  printf 'VER\tbun\tmanaged\t%s\t%s\n' "$("$d" --version 2>/dev/null)" "$d"
done
if command -v go >/dev/null 2>&1; then
  printf 'VER\tgo\tsystem\t%s\t%s\n' "$(go version 2>/dev/null | sed -E 's/.*go([0-9.]+).*/\1/')" "$(command -v go)"
fi
if command -v php >/dev/null 2>&1; then
  printf 'VER\tphp\tsystem\t%s\t%s\n' "$(php -r 'echo PHP_VERSION;' 2>/dev/null)" "$(command -v php)"
fi
`

func (s *Service) RuntimesStatus(ctx context.Context, serverID string) (RuntimesStatus, error) {
	out, _, err := s.run(ctx, serverID, runtimesStatusScript)
	if err != nil {
		return RuntimesStatus{}, err
	}
	return parseRuntimesStatus(out), nil
}

func parseRuntimesStatus(out string) RuntimesStatus {
	status := RuntimesStatus{Users: []string{}, Runtimes: []RuntimeInfo{}}
	versions := map[string][]RuntimeVersion{}
	defaults := map[string]string{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "ARCH\t"):
			status.Arch = strings.TrimSpace(strings.TrimPrefix(line, "ARCH\t"))
		case strings.HasPrefix(line, "USERS\t"):
			for _, user := range strings.Split(strings.TrimPrefix(line, "USERS\t"), ",") {
				user = strings.TrimSpace(user)
				if user != "" {
					status.Users = append(status.Users, user)
				}
			}
		case strings.HasPrefix(line, "DEFAULT\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 3 {
				defaults[fields[1]] = strings.TrimSpace(fields[2])
			}
		case strings.HasPrefix(line, "VER\t"):
			fields := strings.Split(line, "\t")
			if len(fields) < 5 {
				continue
			}
			runtime := strings.TrimSpace(fields[1])
			version := strings.TrimSpace(fields[3])
			if version == "" {
				continue
			}
			entry := RuntimeVersion{Version: version, Source: strings.TrimSpace(fields[2]), Path: strings.TrimSpace(fields[4])}
			duplicate := false
			for _, existing := range versions[runtime] {
				if existing.Version == entry.Version && existing.Path == entry.Path {
					duplicate = true
					break
				}
			}
			if !duplicate {
				versions[runtime] = append(versions[runtime], entry)
			}
		}
	}
	if len(status.Users) == 0 {
		status.Users = []string{"root"}
	}
	if !containsString(status.Users, "root") {
		status.Users = append([]string{"root"}, status.Users...)
	}
	for _, runtime := range runtimeOrder {
		info := RuntimeInfo{
			Runtime:  runtime,
			Label:    runtimeLabels[runtime],
			Versions: versions[runtime],
			Note:     runtimeNotes[runtime],
		}
		for i := range info.Versions {
			if defaults[runtime] != "" && info.Versions[i].Version == defaults[runtime] {
				info.Versions[i].Default = true
			}
		}
		info.Installed = len(info.Versions) > 0
		if info.Versions == nil {
			info.Versions = []RuntimeVersion{}
		}
		status.Runtimes = append(status.Runtimes, info)
	}
	return status
}

type nodeRelease struct {
	Version string          `json:"version"`
	LTS     json.RawMessage `json:"lts"`
}

func (s *Service) AvailableRuntimeVersions(runtime string) ([]RuntimeVersionOption, error) {
	if strings.ToLower(strings.TrimSpace(runtime)) != "node" {
		return []RuntimeVersionOption{}, nil
	}
	list, err := fetchNodeVersions()
	if err != nil || len(list) == 0 {
		return nodeVersionFallback(), nil
	}
	return list, nil
}

func fetchNodeVersions() ([]RuntimeVersionOption, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("https://nodejs.org/dist/index.json")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var releases []nodeRelease
	if err := json.NewDecoder(response.Body).Decode(&releases); err != nil {
		return nil, err
	}
	byMajor := map[string]nodeRelease{}
	for _, release := range releases {
		major := ""
		if m := nodeMajorRe.FindStringSubmatch(release.Version); len(m) == 2 {
			major = m[1]
		}
		if major == "" {
			continue
		}
		if _, ok := byMajor[major]; !ok {
			byMajor[major] = release
		}
	}
	majors := make([]string, 0, len(byMajor))
	for major := range byMajor {
		majors = append(majors, major)
	}
	sort.Slice(majors, func(i, j int) bool {
		a, _ := strconv.Atoi(majors[i])
		b, _ := strconv.Atoi(majors[j])
		return a > b
	})
	activeLTSMajor := ""
	for _, major := range majors {
		if isLTSRelease(byMajor[major]) {
			activeLTSMajor = major
			break
		}
	}
	options := make([]RuntimeVersionOption, 0, len(majors))
	for _, major := range majors {
		release := byMajor[major]
		version := strings.TrimPrefix(release.Version, "v")
		label := version + " (Current)"
		lts := false
		if isLTSRelease(release) {
			lts = true
			if major == activeLTSMajor {
				label = version + " (Active LTS)"
			} else {
				label = version + " (Maintenance LTS)"
			}
		}
		options = append(options, RuntimeVersionOption{Version: version, Label: label, LTS: lts})
	}
	return options, nil
}

func isLTSRelease(release nodeRelease) bool {
	raw := strings.TrimSpace(string(release.LTS))
	return raw != "" && raw != "false"
}

func nodeVersionFallback() []RuntimeVersionOption {
	return []RuntimeVersionOption{
		{Version: "22.11.0", Label: "22.11.0 (Maintenance LTS)", LTS: true},
		{Version: "20.18.0", Label: "20.18.0 (Maintenance LTS)", LTS: true},
		{Version: "18.20.4", Label: "18.20.4 (Maintenance LTS)", LTS: true},
	}
}

func (s *Service) InstallRuntimeVersion(ctx context.Context, serverID string, in InstallRuntimeInput) (SystemActionResult, error) {
	runtime := strings.ToLower(strings.TrimSpace(in.Runtime))
	spec, ok := runtimeLabels[runtime]
	if !ok {
		return SystemActionResult{}, fmt.Errorf("unknown runtime %q", runtime)
	}
	user := strings.TrimSpace(in.User)
	if user == "" {
		user = "root"
	}
	if !safeUnixUser.MatchString(user) {
		return SystemActionResult{}, errors.New("enter a valid user")
	}
	version := strings.TrimSpace(in.Version)

	switch runtime {
	case "node":
		if !safeRuntimeVersion.MatchString(version) {
			return SystemActionResult{}, errors.New("choose a Node.js version to install")
		}
		return s.runSystemAction(ctx, serverID, nodeInstallScript(version), spec+" installed")
	case "bun":
		script := sudoPreamble + `if ! id -u ` + quote(user) + ` >/dev/null 2>&1; then echo "Unknown user ` + user + `." >&2; exit 1; fi
if [ "$(id -un)" = ` + quote(user) + ` ]; then
  sh -c 'curl -fsSL https://bun.sh/install | bash'
else
  su - ` + quote(user) + ` -c 'curl -fsSL https://bun.sh/install | bash'
fi`
		return s.runSystemAction(ctx, serverID, script, spec+" installed for "+user)
	case "go":
		return s.runSystemAction(ctx, serverID, packageInstallScript([]string{"golang-go"}, []string{"golang"}, []string{"go"}), spec+" installed")
	case "php":
		return s.runSystemAction(ctx, serverID, packageInstallScript([]string{"php", "php-fpm"}, []string{"php", "php-fpm"}, []string{"php", "php-fpm"}), spec+" installed")
	default:
		return SystemActionResult{}, fmt.Errorf("installing %s is not supported", spec)
	}
}

func nodeInstallScript(version string) string {
	return sudoPreamble + `ver=` + quote(version) + `
arch=$(uname -m 2>/dev/null)
case "$arch" in
  x86_64|amd64) narch=x64 ;;
  aarch64|arm64) narch=arm64 ;;
  armv7l) narch=armv7l ;;
  *) echo "Unsupported architecture $arch." >&2; exit 1 ;;
esac
base="https://nodejs.org/dist/v$ver"
tarball="node-v$ver-linux-$narch.tar.gz"
tmp=$(mktemp -d) || exit 1
cd "$tmp" || exit 1
if command -v curl >/dev/null 2>&1; then
  curl -fsSLO "$base/$tarball" || { echo "Download failed." >&2; exit 1; }
  curl -fsSLO "$base/SHASUMS256.txt" || { echo "Checksum download failed." >&2; exit 1; }
elif command -v wget >/dev/null 2>&1; then
  wget -q "$base/$tarball" || { echo "Download failed." >&2; exit 1; }
  wget -q "$base/SHASUMS256.txt" || { echo "Checksum download failed." >&2; exit 1; }
else
  echo "curl or wget is required to install Node.js." >&2
  exit 1
fi
grep " $tarball\$" SHASUMS256.txt | sha256sum -c - >/dev/null 2>&1 || { echo "SHA-256 verification failed." >&2; exit 1; }
$SUDO mkdir -p /usr/local/lib/nodejs
$SUDO tar -xzf "$tarball" -C /usr/local/lib/nodejs || { echo "Extraction failed." >&2; exit 1; }
dest="/usr/local/lib/nodejs/node-v$ver-linux-$narch"
[ -x "$dest/bin/node" ] || { echo "Extracted files are missing." >&2; exit 1; }
if ! command -v node >/dev/null 2>&1; then
  for bin in node npm npx; do
    [ -e "$dest/bin/$bin" ] && $SUDO ln -sf "$dest/bin/$bin" "/usr/local/bin/$bin"
  done
fi
cd /
rm -rf "$tmp"
echo "Node.js v$ver installed."`
}

func packageInstallScript(apt, dnf, apk []string) string {
	quoted := func(list []string) string {
		parts := make([]string, 0, len(list))
		for _, pkg := range list {
			parts = append(parts, quote(pkg))
		}
		return strings.Join(parts, " ")
	}
	return sudoPreamble + `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install ` + quoted(apt) + `
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y install ` + quoted(dnf) + `
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y install ` + quoted(dnf) + `
elif command -v apk >/dev/null 2>&1; then $SUDO apk add ` + quoted(apk) + `
else echo "No supported package manager found." >&2; exit 1
fi`
}

func (s *Service) SetRuntimeDefault(ctx context.Context, serverID, runtime, version string) (SystemActionResult, error) {
	runtime = strings.ToLower(strings.TrimSpace(runtime))
	version = strings.TrimSpace(version)
	if runtime != "node" {
		return SystemActionResult{}, fmt.Errorf("changing the default is not supported for %s", runtimeLabels[runtime])
	}
	if !safeRuntimeVersion.MatchString(version) {
		return SystemActionResult{}, errors.New("choose a Node.js version")
	}
	script := sudoPreamble + `arch=$(uname -m 2>/dev/null)
case "$arch" in
  x86_64|amd64) narch=x64 ;;
  aarch64|arm64) narch=arm64 ;;
  armv7l) narch=armv7l ;;
  *) echo "Unsupported architecture $arch." >&2; exit 1 ;;
esac
dest="/usr/local/lib/nodejs/node-v` + version + `-linux-$narch"
[ -x "$dest/bin/node" ] || { echo "That Node.js version is not installed." >&2; exit 1; }
for bin in node npm npx; do
  [ -e "$dest/bin/$bin" ] && $SUDO ln -sf "$dest/bin/$bin" "/usr/local/bin/$bin"
done
echo "Node.js v` + version + ` is now the default."`
	return s.runSystemAction(ctx, serverID, script, "Default Node.js set to v"+version)
}

func (s *Service) UninstallRuntimeVersion(ctx context.Context, serverID, runtime, version string) (SystemActionResult, error) {
	runtime = strings.ToLower(strings.TrimSpace(runtime))
	version = strings.TrimSpace(version)
	if runtime != "node" {
		return SystemActionResult{}, fmt.Errorf("uninstalling versions is not supported for %s", runtimeLabels[runtime])
	}
	if !safeRuntimeVersion.MatchString(version) {
		return SystemActionResult{}, errors.New("choose a Node.js version")
	}
	script := sudoPreamble + `arch=$(uname -m 2>/dev/null)
case "$arch" in
  x86_64|amd64) narch=x64 ;;
  aarch64|arm64) narch=arm64 ;;
  armv7l) narch=armv7l ;;
  *) echo "Unsupported architecture $arch." >&2; exit 1 ;;
esac
dest="/usr/local/lib/nodejs/node-v` + version + `-linux-$narch"
[ -d "$dest" ] || { echo "That Node.js version is not installed." >&2; exit 1; }
if [ -L /usr/local/bin/node ] && [ "$(readlink /usr/local/bin/node)" = "$dest/bin/node" ]; then
  $SUDO rm -f /usr/local/bin/node /usr/local/bin/npm /usr/local/bin/npx
fi
$SUDO rm -rf "$dest"
echo "Node.js v` + version + ` removed."`
	return s.runSystemAction(ctx, serverID, script, "Node.js v"+version+" removed")
}

func (s *Service) InstallNvm(ctx context.Context, serverID, user string) (SystemActionResult, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		user = "root"
	}
	if !safeUnixUser.MatchString(user) {
		return SystemActionResult{}, errors.New("enter a valid user")
	}
	script := sudoPreamble + `if ! id -u ` + quote(user) + ` >/dev/null 2>&1; then echo "Unknown user ` + user + `." >&2; exit 1; fi
NVM_VERSION=v0.40.1
if [ "$(id -un)" = ` + quote(user) + ` ]; then
  curl -fsSL "https://raw.githubusercontent.com/nvm-sh/nvm/$NVM_VERSION/install.sh" | bash
else
  su - ` + quote(user) + ` -c "curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/$NVM_VERSION/install.sh | bash"
fi`
	return s.runSystemAction(ctx, serverID, script, "nvm installed for "+user)
}
