package remote

import (
	"os"
	"strings"
	"testing"
)

func TestTransferScript(t *testing.T) {
	script := transferScript("/root/a file.txt", "/root/dest/a file.txt", false)
	for _, want := range []string{
		"cp -a -- '/root/a file.txt' '/root/dest/a file.txt'",
		"already exists",
		"echo '/root/dest/a file.txt'",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("copy script missing %q:\n%s", want, script)
		}
	}

	moveScript := transferScript("/root/report.pdf", "/root/archive/report.pdf", true)
	if !strings.Contains(moveScript, "mv -- '/root/report.pdf' '/root/archive/report.pdf'") {
		t.Fatalf("move script = %s", moveScript)
	}
}

func TestTransferScriptQuotesUnsafeNames(t *testing.T) {
	script := transferScript("/root/it's here", "/root/dest/it's here", false)
	if !strings.Contains(script, `'/root/it'\''s here'`) {
		t.Fatalf("source was not shell quoted: %s", script)
	}
}

func TestParseMode(t *testing.T) {
	cases := map[string]os.FileMode{
		"0644": 0o644,
		"755":  0o755,
		"600":  0o600,
	}
	for input, want := range cases {
		mode, err := parseMode(input)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if mode.Perm() != want {
			t.Fatalf("%s parsed to %v, want %v", input, mode.Perm(), want)
		}
	}
	for _, input := range []string{"", "8", "abc", "06444"} {
		if _, err := parseMode(input); err == nil {
			t.Fatalf("expected %q to be rejected", input)
		}
	}
}
