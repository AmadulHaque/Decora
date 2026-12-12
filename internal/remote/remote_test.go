package remote

import (
	"strings"
	"testing"
)

func TestParseFree(t *testing.T) {
	out := `              total        used        free      shared  buff/cache   available
Mem:     16800000000  6400000000   200000000   1000000  10000000000  10000000000
Swap:     2000000000   128000000  1872000000`
	memTotal, memUsed, swapTotal, swapUsed := parseFree(out)
	if memTotal != 16800000000 || memUsed != 6400000000 {
		t.Errorf("mem = %d/%d", memUsed, memTotal)
	}
	if swapTotal != 2000000000 || swapUsed != 128000000 {
		t.Errorf("swap = %d/%d", swapUsed, swapTotal)
	}
	if p := percent(memUsed, memTotal); p < 38 || p > 39 {
		t.Errorf("percent = %f, want ~38", p)
	}
}

func TestParseCPUPercent(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want float64
	}{
		{
			name: "procps",
			out:  "%Cpu(s):  2.5 us,  1.5 sy,  0.0 ni, 95.5 id,  0.0 wa,  0.5 hi,  0.0 si,  0.0 st",
			want: 4.5,
		},
		{
			name: "busybox",
			out:  "CPU:   1% usr   0% sys   0% nic  98% idle   0% io   0% irq   0% sirq",
			want: 2,
		},
		{
			name: "darwin",
			out:  "CPU usage: 5.0% user, 10.0% sys, 85.0% idle",
			want: 15,
		},
		{
			name: "missing",
			out:  "",
			want: 0,
		},
	}
	for _, tc := range cases {
		if got := parseCPUPercent(tc.out); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFileNameValidationAndMode(t *testing.T) {
	if _, err := validateFileName("notes.txt"); err != nil {
		t.Errorf("valid file name rejected: %v", err)
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`} {
		if _, err := validateFileName(name); err == nil {
			t.Errorf("invalid file name %q accepted", name)
		}
	}
	if mode, err := parseMode("0644"); err != nil || mode.Perm() != 0o644 {
		t.Errorf("parseMode 0644 = %v, %v", mode, err)
	}
	if mode, err := parseMode("755"); err != nil || mode.Perm() != 0o755 {
		t.Errorf("parseMode 755 = %v, %v", mode, err)
	}
	for _, mode := range []string{"", "8", "9999", "06444"} {
		if _, err := parseMode(mode); err == nil {
			t.Errorf("invalid mode %q accepted", mode)
		}
	}
}

func TestParseShellMarker(t *testing.T) {
	marker := "__DAYSTACK_DONE_7__"
	if code, cwd, ok := parseShellMarker(marker+":0:/root\n", marker); !ok || code != 0 || cwd != "/root" {
		t.Errorf("ok marker: %d %q %v", code, cwd, ok)
	}
	if code, cwd, ok := parseShellMarker(marker+":1:/tmp/a:b\n", marker); !ok || code != 1 || cwd != "/tmp/a:b" {
		t.Errorf("colon cwd: %d %q %v", code, cwd, ok)
	}
	if _, _, ok := parseShellMarker("ordinary output\n", marker); ok {
		t.Error("ordinary output parsed as a marker")
	}
}

func TestParseDisksAndNetwork(t *testing.T) {
	df := `Filesystem      Size  Used Avail Capacity  Mounted on
/dev/vda1       160G   62G   90G      41%  /
/dev/vdb1       500G  210G  265G      44%  /data`
	disks := parseDisks(df)
	if len(disks) != 2 {
		t.Fatalf("disks = %d, want 2", len(disks))
	}
	if disks[1].Mount != "/data" || disks[1].Percent != "44%" {
		t.Errorf("disk = %+v", disks[1])
	}

	ip := `2: eth0    inet 168.144.65.12/24 brd 168.144.65.255 scope global eth0
3: docker0    inet 172.17.0.1/16 brd 172.17.255.255 scope global docker0`
	networks := parseNetwork(ip)
	if len(networks) != 2 || networks[0].Name != "eth0" {
		t.Errorf("networks = %+v", networks)
	}

	ifconfig := `en0: flags=8863<UP>
	inet 192.168.0.18 netmask 0xffffff00 broadcast 192.168.0.255
lo0: flags=8049<UP>
	inet 127.0.0.1 netmask 0xff000000`
	networks = parseNetwork(ifconfig)
	if len(networks) != 2 || networks[0].Address != "192.168.0.18" || networks[0].Name != "en0" {
		t.Errorf("ifconfig networks = %+v", networks)
	}
}

func TestParseServicesAndHumanBytes(t *testing.T) {
	services := parseServices("nginx=active\nredis=inactive\n")
	if len(services) != 2 || !services[0].Active || services[1].Active {
		t.Errorf("services = %+v", services)
	}
	if got := humanBytes(16 * 1024 * 1024 * 1024); !strings.Contains(got, "16.0 GiB") {
		t.Errorf("humanBytes = %q", got)
	}
	if humanBytes(0) != "—" {
		t.Errorf("zero bytes = %q", humanBytes(0))
	}
}

func TestRemotePath(t *testing.T) {
	if got := remotePath("", "/home/app"); got != "/home/app" {
		t.Errorf("empty path = %q", got)
	}
	if got := remotePath("~/logs/app.log", "/home/app"); got != "/home/app/logs/app.log" {
		t.Errorf("home path = %q", got)
	}
	if got := remotePath("/etc/hosts", "/home/app"); got != "/etc/hosts" {
		t.Errorf("absolute path = %q", got)
	}
}

func TestLocalExecKeepsWorkingDirectory(t *testing.T) {
	svc := New(nil)
	result, err := svc.LocalExec("t1", "pwd")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(result.Output) != "~" {
		t.Errorf("initial pwd = %q, want ~", result.Output)
	}

	result, err = svc.LocalExec("t1", "cd /tmp")
	if err != nil {
		t.Fatal(err)
	}
	if result.Cwd != "/tmp" {
		t.Errorf("cwd after cd = %q, want /tmp", result.Cwd)
	}

	result, err = svc.LocalExec("t1", "echo hello")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "hello") {
		t.Errorf("output = %q", result.Output)
	}
	if result.Cwd != "/tmp" {
		t.Errorf("cwd persisted = %q, want /tmp", result.Cwd)
	}

	other, err := svc.LocalExec("t2", "pwd")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(other.Output) != "~" {
		t.Errorf("second terminal cwd = %q, want ~", other.Output)
	}
}
