package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sampleRuntimesStatus() string {
	lines := []string{
		"ARCH\tx86_64",
		"USERS\tdeploy,admin",
		"VER\tnode\tsystem\t22.11.0\t/usr/bin/node",
		"DEFAULT\tnode\t22.11.0",
		"VER\tnode\tmanaged\t24.4.1\t/usr/local/lib/nodejs/node-v24.4.1-linux-x64/bin/node",
		"VER\tbun\tsystem\t1.1.30\t/usr/local/bin/bun",
		"DEFAULT\tbun\t1.1.30",
		"VER\tgo\tsystem\t1.24.0\t/usr/local/go/bin/go",
		"VER\tphp\tsystem\t8.3.6\t/usr/bin/php",
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseRuntimesStatus(t *testing.T) {
	status := parseRuntimesStatus(sampleRuntimesStatus())
	if status.Arch != "x86_64" {
		t.Fatalf("arch = %q", status.Arch)
	}
	if len(status.Users) != 3 || status.Users[0] != "root" {
		t.Fatalf("users = %v", status.Users)
	}
	if len(status.Runtimes) != 4 {
		t.Fatalf("runtimes = %d", len(status.Runtimes))
	}
	node := status.Runtimes[0]
	if !node.Installed || len(node.Versions) != 2 {
		t.Fatalf("node = %+v", node)
	}
	if !node.Versions[0].Default || node.Versions[1].Default {
		t.Fatalf("node defaults = %+v", node.Versions)
	}
	if status.Runtimes[1].Label != "Bun" || !status.Runtimes[1].Installed {
		t.Fatalf("bun = %+v", status.Runtimes[1])
	}
	if status.Runtimes[2].Versions[0].Version != "1.24.0" {
		t.Fatalf("go = %+v", status.Runtimes[2])
	}
}

func TestRuntimeFallback(t *testing.T) {
	list := nodeVersionFallback()
	if len(list) == 0 {
		t.Fatal("fallback is empty")
	}
	for _, option := range list {
		if !option.LTS || option.Label == "" {
			t.Fatalf("unexpected option: %+v", option)
		}
	}
}

func TestNodeInstallScriptParses(t *testing.T) {
	scripts := map[string]string{
		"node": nodeInstallScript("24.4.1"),
		"go":   packageInstallScript([]string{"golang-go"}, []string{"golang"}, []string{"go"}),
		"php":  packageInstallScript([]string{"php", "php-fpm"}, []string{"php", "php-fpm"}, []string{"php", "php-fpm"}),
	}
	for name, script := range scripts {
		file := filepath.Join(t.TempDir(), name+".sh")
		if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("sh", "-n", file).CombinedOutput(); err != nil {
			t.Fatalf("%s did not parse: %v\n%s\n%s", name, err, out, script)
		}
	}
}

func TestInstallRuntimeRejectsInvalid(t *testing.T) {
	s := &Service{}
	if _, err := s.InstallRuntimeVersion(t.Context(), "srv", InstallRuntimeInput{Runtime: "node", Version: "24; rm -rf /"}); err == nil {
		t.Fatal("expected invalid node version rejection")
	}
	if _, err := s.InstallNvm(t.Context(), "srv", "root; rm -rf /"); err == nil {
		t.Fatal("expected invalid user rejection")
	}
	if _, err := s.SetRuntimeDefault(t.Context(), "srv", "php", "8.3"); err == nil {
		t.Fatal("expected unsupported runtime rejection")
	}
}
