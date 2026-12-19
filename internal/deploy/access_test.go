package deploy

import (
	"strings"
	"testing"
)

func TestChooseFreePortAndConflicts(t *testing.T) {
	used := map[int]bool{8000: true, 8001: true}
	if got := ChooseFreePort(used); got != 8002 {
		t.Fatalf("free port = %d, want 8002", got)
	}
	all := map[int]bool{}
	for p := AccessPortMin; p <= AccessPortMax; p++ {
		all[p] = true
	}
	if got := ChooseFreePort(all); got != 0 {
		t.Errorf("full range should return 0, got %d", got)
	}
	listen := ParseListeningPorts("LISTEN 0 511 0.0.0.0:8100 0.0.0.0:*\nLISTEN 0 511 [::]:8443 [::]:*")
	if !listen[8100] || !listen[8443] || listen[8002] {
		t.Errorf("listening parse = %+v", listen)
	}
}

func TestNormalizeAccessInput(t *testing.T) {
	in, err := NormalizeAccessInput(DeployAccessInput{Mode: "port", Port: 7999}, 0)
	if err == nil || in.Port != 7999 {
		t.Errorf("out-of-range port should fail: %+v err=%v", in, err)
	}
	in, err = NormalizeAccessInput(DeployAccessInput{Mode: "port", Port: 8100}, 0)
	if err != nil || in.Port != 8100 {
		t.Errorf("valid port failed: %v", err)
	}
	in, err = NormalizeAccessInput(DeployAccessInput{Mode: "domain", Domain: "https://app.example.com/"}, 8101)
	if err != nil || in.Domain != "app.example.com" || in.Port != 8101 {
		t.Errorf("domain should keep existing port: %+v err=%v", in, err)
	}
	in, err = NormalizeAccessInput(DeployAccessInput{Mode: "domain", Domain: "app.example.com", DisablePort: true}, 8101)
	if err != nil || in.Port != 0 {
		t.Errorf("disable port = %+v err=%v", in, err)
	}
}

func TestBuildNginxVhostStaticLaravelAndDomain(t *testing.T) {
	static := BuildNginxVhost("landing", "static", "", 8123, "/var/www/landing/current", "", "")
	for _, want := range []string{"listen 8123;", "server_name _;", "root /var/www/landing/current;", "try_files $uri $uri/ =404;"} {
		if !strings.Contains(static, want) {
			t.Errorf("static vhost missing %q:\n%s", want, static)
		}
	}
	laravel := BuildNginxVhost("app", "laravel", "app.example.com", 8124, "/var/www/app/current/public", "/run/php/php8.3-fpm.sock", "")
	for _, want := range []string{"listen 8124;", "listen 80;", "server_name app.example.com;", "try_files $uri $uri/ /index.php?$query_string;", "fastcgi_pass unix:/run/php/php8.3-fpm.sock;"} {
		if !strings.Contains(laravel, want) {
			t.Errorf("laravel vhost missing %q:\n%s", want, laravel)
		}
	}
	proxy := BuildNginxVhost("api", "node", "", 8125, "/var/www/api/current", "", "3000")
	if !strings.Contains(proxy, "proxy_pass http://127.0.0.1:3000;") || strings.Contains(proxy, "root ") {
		t.Errorf("proxy vhost wrong:\n%s", proxy)
	}
	if got := BuildAccessURL("203.0.113.10", 8123, ""); got != "http://203.0.113.10:8123" {
		t.Errorf("url = %q", got)
	}
	if got := BuildAccessURL("203.0.113.10", 8124, "app.example.com"); got != "https://app.example.com" {
		t.Errorf("domain url = %q", got)
	}
}
