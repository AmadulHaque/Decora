package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sampleDatabaseStatus() string {
	lines := []string{
		"IP\t103.42.5.212",
		"ENGINE\tpostgresql\tpsql (PostgreSQL) 16.16 (Ubuntu 16.16-0ubuntu0.24.04.1)\tactive\tenabled\tpostgresql",
		"DB\trongomonch_db|98.7 MB|deploy|UTF8",
		"DB\tpostgres|7.5 MB|postgres|UTF8",
		"DB\ttemplate0|7.3 MB|\tUTF8",
		"USER\tdeploy|login",
		"USER\tpostgres|superuser",
		"LOG\t/var/log/postgresql/postgresql-16-main.log",
		"CONF\t/etc/postgresql/16/main/postgresql.conf",
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseDatabasesStatus(t *testing.T) {
	status := parseDatabasesStatus(sampleDatabaseStatus(), "postgresql")
	if status.ServerIP != "103.42.5.212" {
		t.Fatalf("ip = %q", status.ServerIP)
	}
	if len(status.Engines) != 4 {
		t.Fatalf("engines = %d", len(status.Engines))
	}
	pg := status.Engines[0]
	if pg.Engine != "postgresql" || !pg.Installed || !pg.Active || !pg.BootEnabled {
		t.Fatalf("unexpected engine: %+v", pg)
	}
	if pg.Version != "16.16" {
		t.Fatalf("version = %q", pg.Version)
	}
	if len(status.Databases) != 3 {
		t.Fatalf("databases = %d", len(status.Databases))
	}
	if status.Databases[0].Name != "rongomonch_db" || status.Databases[0].Owner != "deploy" {
		t.Fatalf("unexpected database: %+v", status.Databases[0])
	}
	if !status.Databases[1].System || !status.Databases[2].System {
		t.Fatal("system databases were not marked")
	}
	if len(status.Users) != 2 || status.Users[0].Name != "deploy" || status.Users[1].Role != "superuser" {
		t.Fatalf("users = %+v", status.Users)
	}
	if len(status.LogPaths) != 1 || len(status.ConfigFiles) != 1 {
		t.Fatalf("paths: logs=%v config=%v", status.LogPaths, status.ConfigFiles)
	}
}

func TestNormalizeDBVersion(t *testing.T) {
	cases := []struct{ engine, raw, want string }{
		{"postgresql", "psql (PostgreSQL) 16.16 (Ubuntu)", "16.16"},
		{"mysql", "mysql  Ver 15.1 Distrib 10.11.6-MariaDB, for debian-linux-gnu", "10.11.6"},
		{"redis", "Redis server v=7.0.15 sha=00000000:0 malloc=jemalloc", "7.0.15"},
	}
	for _, tc := range cases {
		if got := normalizeDBVersion(tc.engine, tc.raw); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.engine, got, tc.want)
		}
	}
}

func TestDatabaseValidationRejectsInjection(t *testing.T) {
	s := &Service{}
	if _, err := s.CreateDatabase(t.Context(), "srv", CreateDatabaseInput{Engine: "postgresql", Name: "db;DROP"}); err == nil {
		t.Fatal("expected invalid database name rejection")
	}
	if _, err := s.CreateDatabase(t.Context(), "srv", CreateDatabaseInput{Engine: "postgresql", Name: "db", Owner: "postgres;rm -rf /"}); err == nil {
		t.Fatal("expected invalid owner rejection")
	}
	if _, err := s.GrantDatabaseUser(t.Context(), "srv", GrantDatabaseInput{Engine: "postgresql", Database: "db", User: "deploy", Privileges: "ALL; DROP"}); err == nil {
		t.Fatal("expected unsupported privileges rejection")
	}
	if _, err := s.DatabaseConsole(t.Context(), "srv", "redis", "", "GET key; rm -rf /"); err == nil {
		t.Fatal("expected redis argument rejection")
	}
}

func TestDatabaseScriptsParse(t *testing.T) {
	scripts := map[string]string{
		"status-postgres": databaseStatusScript("postgresql"),
		"status-mysql":    databaseStatusScript("mysql"),
		"pg-exec":         pgExecScript("CREATE DATABASE x;"),
		"my-exec":         myExecScript("CREATE DATABASE x;"),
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

func TestParseMySQLAndMariaDBStatus(t *testing.T) {
	cases := []struct {
		service, label, pkg string
	}{
		{"mariadb", "MariaDB", "mariadb-server"},
		{"mysql", "MySQL", "mysql-server"},
	}
	for _, tc := range cases {
		out := "IP\t10.0.0.2\nENGINE\tmysql\tmysql Ver 15.1\tactive\tenabled\t" + tc.service + "\n"
		status := parseDatabasesStatus(out, "mysql")
		var entry DatabaseEngine
		for _, engine := range status.Engines {
			if engine.Engine == "mysql" {
				entry = engine
			}
		}
		if !entry.Installed || entry.Label != tc.label || entry.Package != tc.pkg || entry.Service != tc.service {
			t.Errorf("%s entry = %+v", tc.service, entry)
		}
	}
}

func TestDatabaseInstallVariants(t *testing.T) {
	cases := []struct {
		engine, action, pkg, message string
	}{
		{"mysql", "install:mysql", "mysql-server", "MySQL installed"},
		{"mysql", "install:mariadb", "mariadb-server", "MariaDB installed"},
		{"mysql", "uninstall:mysql", "mysql-server", "MySQL removed"},
		{"mysql", "uninstall:mariadb", "mariadb-server", "MariaDB removed"},
		{"postgresql", "install:postgresql", "postgresql", "PostgreSQL installed"},
		{"mongodb", "install:mongodb", "mongodb-org", "MongoDB installed"},
		{"redis", "install:redis", "redis-server", "Redis installed"},
		{"mysql", "start:mariadb", "", "Started mariadb"},
	}
	dir := t.TempDir()
	for i, tc := range cases {
		script, message, err := buildDatabaseAction(tc.engine, tc.action)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.engine, tc.action, err)
		}
		if message != tc.message {
			t.Errorf("%s %s message = %q, want %q", tc.engine, tc.action, message, tc.message)
		}
		if tc.pkg != "" && !strings.Contains(script, tc.pkg) {
			t.Errorf("%s %s script missing package %q:\n%s", tc.engine, tc.action, tc.pkg, script)
		}
		file := filepath.Join(dir, strings.ReplaceAll(tc.engine+"-"+tc.action, ":", "-")+".sh")
		if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("sh", "-n", file).CombinedOutput(); err != nil {
			t.Errorf("%s %s did not parse: %v\n%s", tc.engine, tc.action, err, out)
		}
		_ = i
	}
	for _, bad := range []struct{ engine, action string }{
		{"mysql", "install:postgresql"},
		{"redis", "install:mysql"},
		{"postgresql", "explode"},
	} {
		if _, _, err := buildDatabaseAction(bad.engine, bad.action); err == nil {
			t.Errorf("expected error for %s %s", bad.engine, bad.action)
		}
	}
}
