package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseProcessesStatus(t *testing.T) {
	lines := []string{
		"LOAD\t0.18 0.13 0.09 1/200 12345",
		"PROC\t108434\tdeploy\t1.2\t0.8\t70963\t8023\tphp\tphp /usr/bin/php /var/www/app/artisan queue:work",
		"PROC\t119333\troot\t0.7\t0.1\t11534\t27\tsystemd\t/usr/lib/systemd/systemd --user",
		"PROC\t845\tredis\t0.4\t0.2\t17203\t172800\tredis-server\t/usr/bin/redis-server 127.0.0.1:6379",
		"PROC\t5\troot\t0.0\t0.0\t0\t100\t[kthreadd]\t[kthreadd]",
	}
	status := parseProcessesStatus(strings.Join(lines, "\n"))
	if status.Load != "0.18 0.13 0.09" || status.Total != 200 {
		t.Fatalf("load=%q total=%d", status.Load, status.Total)
	}
	if len(status.Processes) != 4 {
		t.Fatalf("processes = %d", len(status.Processes))
	}
	first := status.Processes[0]
	if first.PID != 108434 || first.User != "deploy" || first.CPU != 1.2 {
		t.Fatalf("first = %+v", first)
	}
	if first.RSS != "69.3 MB" || first.Uptime != "2h 13m" {
		t.Fatalf("first rss/uptime = %q/%q", first.RSS, first.Uptime)
	}
	if first.Command != "php /usr/bin/php /var/www/app/artisan queue:work" {
		t.Fatalf("command = %q", first.Command)
	}
	if status.Processes[2].Uptime != "2d 0h" {
		t.Fatalf("redis uptime = %q", status.Processes[2].Uptime)
	}
	if !status.Processes[3].Kernel {
		t.Fatal("kernel thread was not flagged")
	}
}

func TestParseServicesStatus(t *testing.T) {
	lines := []string{
		"FAILED\t1",
		"FILE\tapparmor.service\tenabled",
		"FILE\tapport.service\tenabled",
		"FILE\tapt-daily.service\tstatic",
		"FILE\tcaddy.service\tenabled",
		"FILE\tconsole-getty.service\tdisabled",
		"UNIT\tapparmor.service\texited\texited\tLoad AppArmor profiles",
		"UNIT\tapport.service\texited\texited\tautomatic crash report generation",
		"UNIT\tapt-daily.service\tdead\tdead\tDaily apt download activities",
		"UNIT\tcaddy.service\tfailed\tfailed\tcaddy.service",
	}
	status := parseServicesStatus(strings.Join(lines, "\n"))
	if status.Failed != 1 {
		t.Fatalf("failed = %d", status.Failed)
	}
	if len(status.Services) != 5 {
		t.Fatalf("services = %d", len(status.Services))
	}
	if status.Services[0].Name != "apparmor" || status.Services[0].Boot != "enabled" || status.Services[0].State != "exited" {
		t.Fatalf("first service = %+v", status.Services[0])
	}
	if status.Services[2].Boot != "static" {
		t.Fatalf("apt-daily boot = %q", status.Services[2].Boot)
	}
	caddy := status.Services[3]
	if !caddy.Failed || caddy.State != "failed" || caddy.Description != "caddy.service" {
		t.Fatalf("caddy = %+v", caddy)
	}
	if status.Services[4].Boot != "disabled" {
		t.Fatalf("console-getty boot = %q", status.Services[4].Boot)
	}
}

func TestParseListeningPortInfos(t *testing.T) {
	lines := []string{
		"Netid State  Recv-Q Send-Q Local Address:Port Peer Address:Port Process",
		`tcp   LISTEN 0      4096   0.0.0.0:22       0.0.0.0:*    users:(("sshd",pid=886,fd=3))`,
		`tcp   LISTEN 0      4096   [::]:22          [::]:*       users:(("sshd",pid=886,fd=4))`,
		`udp   UNCONN 0      0      127.0.0.53%lo:53 0.0.0.0:*    users:(("systemd-resolve",pid=766,fd=12))`,
		`tcp   LISTEN 0      4096   0.0.0.0:5432     0.0.0.0:*    users:(("postgres",pid=942,fd=5))`,
		"Proto Recv-Q Send-Q Local Address Foreign Address State PID/Program name",
		"tcp        0      0 0.0.0.0:80              0.0.0.0:*               LISTEN      904/nginx",
	}
	ports := parseListeningPortInfos(strings.Join(lines, "\n"))
	if len(ports) != 5 {
		t.Fatalf("ports = %+v", ports)
	}
	if ports[0].Port != 22 || ports[0].Address != "0.0.0.0" || ports[0].Process != "sshd" || ports[0].PID != 886 {
		t.Fatalf("first port = %+v", ports[0])
	}
	if ports[2].Port != 53 || ports[2].Address != "127.0.0.53%lo" || ports[2].Proto != "udp" {
		t.Fatalf("udp port = %+v", ports[2])
	}
	if ports[4].Port != 5432 || ports[4].Process != "postgres" || ports[4].PID != 942 {
		t.Fatalf("postgres port = %+v", ports[4])
	}
	netstatOnly := parseListeningPortInfos("tcp        0      0 0.0.0.0:80              0.0.0.0:*               LISTEN      904/nginx")
	if len(netstatOnly) != 1 || netstatOnly[0].Process != "nginx" || netstatOnly[0].PID != 904 {
		t.Fatalf("netstat parse = %+v", netstatOnly)
	}
}

func TestProcessScriptsParse(t *testing.T) {
	scripts := map[string]string{
		"processes": processesScript,
		"services":  servicesScript,
		"ports":     listeningPortsScript,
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

func TestProcessActionValidation(t *testing.T) {
	s := &Service{}
	if _, err := s.ProcessAction(t.Context(), "srv", 1, "term"); err == nil {
		t.Fatal("expected pid 1 rejection")
	}
	if _, err := s.ProcessAction(t.Context(), "srv", 100, "explode"); err == nil {
		t.Fatal("expected unknown action rejection")
	}
	if _, err := s.ServiceAction(t.Context(), "srv", "nginx; rm -rf /", "status"); err == nil {
		t.Fatal("expected invalid service rejection")
	}
}
