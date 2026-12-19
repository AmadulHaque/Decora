package remote

import (
	"strings"
	"testing"
)

func TestBuildFolderPermissionCommands(t *testing.T) {
	cmds, err := BuildFolderPermissionCommands("deploy", "/var/www/app/uploads", "write", false, "www-data")
	if err != nil || len(cmds) != 2 {
		t.Fatalf("cmds=%v err=%v", cmds, err)
	}
	if !strings.Contains(cmds[0], "chown -R 'deploy:www-data' '/var/www/app/uploads'") || !strings.Contains(cmds[1], "chmod -R u+rwX,g+rwX,o+rX '/var/www/app/uploads'") {
		t.Errorf("write commands = %v", cmds)
	}
	owner, _ := BuildFolderPermissionCommands("deploy", "/var/www/app", "owner", false, "www-data")
	if !strings.Contains(owner[1], "o-rwx") {
		t.Errorf("owner commands = %v", owner)
	}
	revoke, _ := BuildFolderPermissionCommands("deploy", "/var/www/app", "write", true, "www-data")
	if len(revoke) != 1 || !strings.Contains(revoke[0], "g-w,o-w") {
		t.Errorf("revoke commands = %v", revoke)
	}
	if _, err := BuildFolderPermissionCommands("deploy", "/var/www/../etc", "write", false, "www-data"); err == nil {
		t.Error("path traversal accepted")
	}
	if _, err := BuildFolderPermissionCommands("bad user", "/var/www/app", "read", false, "www-data"); err == nil {
		t.Error("invalid user accepted")
	}
}

func TestParseUserFolderPermissions(t *testing.T) {
	out := strings.Join([]string{
		"HOME\t/home/deploy",
		"SHELL\t/bin/bash",
		"GROUP\tdeploy",
		"GROUP\twww-data",
		"GROUP\tsudo",
		"SUDO\t1",
		"SUDORULE\tdecora-deploy",
		"FOLDER\t/var/www/app\tdeploy\twww-data\t775",
		"FOLDER\t/var/www/app/shared\troot\twww-data\t775",
		"FOLDER\t/var/www/other\troot\troot\t700",
		"FOLDER\t/var/www/public\troot\twww-data\t755",
	}, "\n")
	perms := parseUserFolderPermissions(out, "deploy")
	if !perms.Sudo || len(perms.Groups) != 3 || perms.Home != "/home/deploy" || perms.SudoRules != "decora-deploy" {
		t.Fatalf("perms = %+v", perms)
	}
	byPath := map[string]UserFolderAccess{}
	for _, f := range perms.Folders {
		byPath[f.Path] = f
	}
	if byPath["/var/www/app"].Access != "owner" {
		t.Errorf("app access = %+v", byPath["/var/www/app"])
	}
	if byPath["/var/www/app/shared"].Access != "write" {
		t.Errorf("shared access = %+v", byPath["/var/www/app/shared"])
	}
	if byPath["/var/www/public"].Access != "read" {
		t.Errorf("public access = %+v", byPath["/var/www/public"])
	}
	if _, ok := byPath["/var/www/other"]; ok {
		t.Error("private root folder should not be listed")
	}
	if len(perms.WritablePaths) != 2 {
		t.Errorf("writable = %v", perms.WritablePaths)
	}
}
