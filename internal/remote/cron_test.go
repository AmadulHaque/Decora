package remote

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sampleCronStatus() string {
	raw := `# nightly backup
0 3 * * * /usr/local/bin/backup.sh
MAILTO=root
@reboot /usr/local/bin/start.sh
`
	sys := "SHELL=/bin/sh\n17 * * * * root cd / && run-parts --report /etc/cron.hourly\n"
	lines := []string{
		"TZ\t+0600",
		"ACTIVE\t1",
		"ENABLED\t1",
		"USERS\tdeploy,admin",
		"CRON\t" + base64.StdEncoding.EncodeToString([]byte(raw)),
		"SYSFILE\t/etc/crontab\t" + base64.StdEncoding.EncodeToString([]byte(sys)),
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseCronStatus(t *testing.T) {
	status := parseCronStatus(sampleCronStatus(), "root")
	if !status.Active || !status.BootEnabled {
		t.Fatalf("state: active=%v boot=%v", status.Active, status.BootEnabled)
	}
	if status.Timezone != "+06" {
		t.Fatalf("timezone = %q", status.Timezone)
	}
	if len(status.Jobs) != 2 {
		t.Fatalf("jobs = %+v", status.Jobs)
	}
	first := status.Jobs[0]
	if first.Schedule != "0 3 * * *" || first.Command != "/usr/local/bin/backup.sh" {
		t.Fatalf("first job = %+v", first)
	}
	if first.Comment != "nightly backup" || first.CommentLine != 1 || first.Line != 2 {
		t.Fatalf("first job comment = %+v", first)
	}
	second := status.Jobs[1]
	if second.Schedule != "@reboot" || second.Command != "/usr/local/bin/start.sh" {
		t.Fatalf("second job = %+v", second)
	}
	if len(status.Variables) != 1 || status.Variables[0].Name != "MAILTO" || status.Variables[0].Value != "root" {
		t.Fatalf("variables = %+v", status.Variables)
	}
	if len(status.SystemFiles) != 1 || !strings.Contains(status.SystemFiles[0].Content, "cron.hourly") {
		t.Fatalf("system files = %+v", status.SystemFiles)
	}
}

func TestValidateCron(t *testing.T) {
	if err := validateCronSchedule("0 3 * * *"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateCronSchedule("@daily"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateCronSchedule("0 3 * *"); err == nil {
		t.Fatal("expected short schedule rejection")
	}
	if err := validateCronCommand(""); err == nil {
		t.Fatal("expected empty command rejection")
	}
	if err := validateCronCommand("echo hi\nrm -rf /"); err == nil {
		t.Fatal("expected newline rejection")
	}
	if _, _, ok := splitCronLine("0 3 * * * /bin/backup"); !ok {
		t.Fatal("expected valid cron line")
	}
}

func TestCronScriptsParse(t *testing.T) {
	if out, err := exec.Command("sh", "-n", writeTempScript(t, "status", cronStatusScript("root"))).CombinedOutput(); err != nil {
		t.Fatalf("status script did not parse: %v\n%s", err, out)
	}
}

func writeTempScript(t *testing.T, name, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name+".sh")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}
