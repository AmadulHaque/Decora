package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sampleUsersStatus() string {
	lines := []string{
		"CURRENT\troot",
		"ADMINGROUP\tsudo",
		"USER\troot\t0\t0\troot\t/root\t/bin/bash",
		"USER\tdaemon\t1\t1\tdaemon\t/usr/sbin\t/usr/sbin/nologin",
		"USER\tdeploy\t1000\t1000\tDeploy Bot\t/home/deploy\t/bin/bash",
		"GROUP\troot\t0\t",
		"GROUP\tdaemon\t1\t",
		"GROUP\tsudo\t27\tdeploy",
		"GROUP\twww-data\t33\tdeploy",
		"GROUP\tdeploy\t1000\t",
		"LOCK\troot\t*",
		"LOCK\tdaemon\t!",
		"LOCK\tdeploy\t$\t20454",
		"LAST\troot     pts/0        103.42.5.212    2026-12-12T20:01:00+06:00   still logged in",
		"LAST\tdeploy   pts/1        10.0.0.5        2026-12-12T18:01:00+06:00 - 18:30   (00:29)",
		"LAST\treboot   system boot  6.8.0-45-generic 2026-12-12T10:00:00+06:00",
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseUsersStatus(t *testing.T) {
	status := parseUsersStatus(sampleUsersStatus())
	if status.CurrentUser != "root" || status.AdminGroup != "sudo" {
		t.Fatalf("current/admin = %q/%q", status.CurrentUser, status.AdminGroup)
	}
	if len(status.Users) != 3 {
		t.Fatalf("users = %d", len(status.Users))
	}
	root := status.Users[0]
	if root.Name != "root" || root.UID != 0 || !root.Root || !root.Current || !root.Locked {
		t.Fatalf("root = %+v", root)
	}
	if root.Groups[0] != "root" || root.LastLogin != "Dec 12, 2026 at 8:01 PM" {
		t.Fatalf("root groups/last = %v / %q", root.Groups, root.LastLogin)
	}
	if !status.Users[1].System || status.Users[1].Name != "daemon" {
		t.Fatalf("daemon = %+v", status.Users[1])
	}
	deploy := status.Users[2]
	if deploy.Name != "deploy" || deploy.UID != 1000 || deploy.System || !deploy.Admin || deploy.Locked {
		t.Fatalf("deploy = %+v", deploy)
	}
	if strings.Join(deploy.Groups, ",") != "deploy,sudo,www-data" {
		t.Fatalf("deploy groups = %v", deploy.Groups)
	}
	if deploy.PrimaryGroup != "deploy" || deploy.Gecos != "Deploy Bot" {
		t.Fatalf("deploy primary/gecos = %q/%q", deploy.PrimaryGroup, deploy.Gecos)
	}
	if deploy.LastLogin != "Dec 12, 2026 at 6:01 PM" {
		t.Fatalf("deploy last = %q", deploy.LastLogin)
	}
	if deploy.Expires != "2026-01-01" {
		t.Fatalf("deploy expires = %q", deploy.Expires)
	}

	groups := map[string]SystemGroup{}
	for _, group := range status.Groups {
		groups[group.Name] = group
	}
	if strings.Join(groups["sudo"].Members, ",") != "deploy" {
		t.Fatalf("sudo members = %v", groups["sudo"].Members)
	}
	if strings.Join(groups["deploy"].Members, ",") != "deploy" || !groups["deploy"].Primary {
		t.Fatalf("deploy group = %+v", groups["deploy"])
	}
	if strings.Join(groups["root"].Members, ",") != "root" || !groups["root"].System {
		t.Fatalf("root group = %+v", groups["root"])
	}
}

func TestUserValidation(t *testing.T) {
	if err := validateAccountName("Deploy"); err == nil {
		t.Fatal("expected uppercase name rejection")
	}
	if err := validateAccountName("deploy"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateShell("/bin/bash"); err != nil {
		t.Fatalf("unexpected shell error: %v", err)
	}
	if err := validateShell("bash"); err == nil {
		t.Fatal("expected relative shell rejection")
	}
	if _, err := validateExpiry("2026-12-12"); err != nil {
		t.Fatalf("unexpected expiry error: %v", err)
	}
	if _, err := validateExpiry("12/12/2026"); err == nil {
		t.Fatal("expected invalid expiry rejection")
	}
	if err := validateSSHKey("ssh-ed25519 AAAAC3Nza user@host"); err != nil {
		t.Fatalf("unexpected key error: %v", err)
	}
	if err := validateSSHKey("not-a-key"); err == nil {
		t.Fatal("expected invalid key rejection")
	}
	if _, err := validateGroupNames([]string{"sudo; rm -rf /"}); err == nil {
		t.Fatal("expected invalid group rejection")
	}
}

func TestUserScriptsParse(t *testing.T) {
	scripts := map[string]string{
		"status": usersStatusScript,
		"create": createUserScript(CreateUserInput{
			Name:                "deploy",
			FullName:            "Deploy Bot",
			Password:            "s3cr'et",
			Shell:               "/bin/bash",
			PrimaryGroup:        "__new__",
			Home:                "/home/deploy",
			CreateHome:          true,
			Groups:              []string{"sudo", "www-data"},
			Admin:               true,
			Expires:             "2026-12-12",
			ForcePasswordChange: true,
			SSHKey:              "ssh-ed25519 AAAAC3Nza user@host",
		}, []string{"sudo", "www-data"}, "2026-12-12"),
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
