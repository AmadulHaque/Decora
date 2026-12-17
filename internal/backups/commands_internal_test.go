package backups

import (
	"strings"
	"testing"
)

func TestEngineCommandFlagsAndCredentialSafety(t *testing.T) {
	dir := "/tmp/decora-test"
	tmpFile := dir + "/backup.dump"
	src := engineSource{
		Engine: "postgresql", Database: "appdb", Host: "db.internal", Port: 5432,
		Username: "app", Password: "s3cret-pg",
	}
	plan, err := planBackupCommand(Job{Type: TypeDatabase}, src, dir, tmpFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pg_dump -Fc", "-h 'db.internal'", "-p 5432", "-U 'app'", "-d 'appdb'"} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("pg_dump script missing %q: %s", want, plan.Script)
		}
	}
	if strings.Contains(plan.Script, src.Password) {
		t.Error("pg password appeared in the pg_dump command text")
	}
	envData := string(plan.SecretFiles[dir+"/env"])
	if !strings.Contains(envData, "PGPASSWORD='s3cret-pg'") {
		t.Errorf("pg env file = %q", envData)
	}

	mysql := src
	mysql.Engine, mysql.Database, mysql.Host, mysql.Port, mysql.Username, mysql.Password = "mysql", "analytics", "10.0.0.5", 3306, "root", "s3cret-my"
	plan, err = planBackupCommand(Job{Type: TypeDatabase}, mysql, dir, dir+"/backup.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mysqldump --single-transaction --routines --triggers", "-h '10.0.0.5'", "-P 3306", "-u 'root'", "'analytics'", "> "} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("mysqldump script missing %q: %s", want, plan.Script)
		}
	}
	if strings.Contains(plan.Script, mysql.Password) {
		t.Error("mysql password appeared in the mysqldump command text")
	}
	if !strings.Contains(string(plan.SecretFiles[dir+"/env"]), "MYSQL_PWD='s3cret-my'") {
		t.Errorf("mysql env file = %q", plan.SecretFiles[dir+"/env"])
	}

	mongo := src
	mongo.Engine, mongo.Database, mongo.Host, mongo.Port, mongo.Username, mongo.Password = "mongodb", "shop", "127.0.0.1", 27017, "mongo", "s3cret-mongo"
	plan, err = planBackupCommand(Job{Type: TypeDatabase}, mongo, dir, dir+"/backup.archive")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mongodump --archive=", "--gzip", "--db 'shop'", "--username 'mongo'", "--config "} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("mongodump script missing %q: %s", want, plan.Script)
		}
	}
	if strings.Contains(plan.Script, mongo.Password) {
		t.Error("mongo password appeared in the mongodump command text")
	}
	if !strings.Contains(string(plan.SecretFiles[dir+"/mongo.yml"]), "s3cret-mongo") {
		t.Error("mongo config file did not carry the password")
	}

	redis := src
	redis.Engine, redis.Database, redis.Host, redis.Port, redis.Username, redis.Password = "redis", "0", "127.0.0.1", 6379, "", "s3cret-redis"
	plan, err = planBackupCommand(Job{Type: TypeDatabase}, redis, dir, dir+"/dump.rdb")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"redis-cli", "--rdb ", "-p 6379"} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("redis script missing %q: %s", want, plan.Script)
		}
	}
	if strings.Contains(plan.Script, redis.Password) {
		t.Error("redis password appeared in the redis-cli command text")
	}
	if !strings.Contains(string(plan.SecretFiles[dir+"/env"]), "REDISCLI_AUTH='s3cret-redis'") {
		t.Errorf("redis env file = %q", plan.SecretFiles[dir+"/env"])
	}

	// File jobs use tar.gz (or tar when compression is off) and honour excludes.
	fileJob := Job{Type: TypeFiles, SourcePath: "/var/www/app", Compression: true, ExcludePatterns: []string{"*.log", "cache"}}
	plan, err = planBackupCommand(fileJob, engineSource{}, dir, dir+"/files.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tar --exclude='*.log' --exclude='cache' -czf", "-C '/var/www/app'"} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("tar script missing %q: %s", want, plan.Script)
		}
	}
	fileJob.Compression = false
	plan, _ = planBackupCommand(fileJob, engineSource{}, dir, dir+"/files.tar")
	if !strings.Contains(plan.Script, "-cf") || strings.Contains(plan.Script, "-czf") {
		t.Errorf("uncompressed tar script = %s", plan.Script)
	}
}

func TestRestoreCommandFlagsAndManualRedisRestart(t *testing.T) {
	dir := "/tmp/decora-restore-test"
	file := dir + "/backup.dump"
	pg := engineSource{Engine: "postgresql", Database: "restore_test", Host: "127.0.0.1", Port: 5432, Username: "app", Password: "secret"}
	plan, err := planRestoreCommand("postgresql", pg, file, dir+"/env")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pg_restore --clean --if-exists --no-owner", "-d 'restore_test'", "'" + file + "'"} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("pg_restore script missing %q: %s", want, plan.Script)
		}
	}
	if strings.Contains(plan.Script, pg.Password) {
		t.Error("postgres restore password in command text")
	}
	verify, err := planRestoreVerifyCommand("postgresql", pg, dir+"/verify-env")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"psql", "count(*)", "information_schema.tables"} {
		if !strings.Contains(verify.Script, want) {
			t.Errorf("psql verify missing %q: %s", want, verify.Script)
		}
	}

	my := engineSource{Engine: "mysql", Database: "restore_test", Host: "10.0.0.5", Port: 3306, Username: "root", Password: "secret"}
	plan, _ = planRestoreCommand("mysql", my, file, dir+"/env")
	for _, want := range []string{"mysql -h '10.0.0.5'", "-P 3306", "-u 'root'", "'restore_test'", " < "} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("mysql restore script missing %q: %s", want, plan.Script)
		}
	}
	verify, _ = planRestoreVerifyCommand("mysql", my, dir+"/verify-env")
	for _, want := range []string{"mysql -h", "SELECT COUNT(*)", "information_schema.tables"} {
		if !strings.Contains(verify.Script, want) {
			t.Errorf("mysql verify missing %q: %s", want, verify.Script)
		}
	}

	mo := engineSource{Engine: "mongodb", Database: "shop", Host: "127.0.0.1", Port: 27017, Username: "mongo", Password: "secret"}
	plan, _ = planRestoreCommand("mongodb", mo, file, dir+"/env")
	for _, want := range []string{"mongorestore --archive=", "--gzip", "--nsInclude 'shop.*'"} {
		if !strings.Contains(plan.Script, want) {
			t.Errorf("mongorestore script missing %q: %s", want, plan.Script)
		}
	}
	verify, _ = planRestoreVerifyCommand("mongodb", mo, dir+"/verify-env")
	if !strings.Contains(verify.Script, "mongosh") {
		t.Errorf("mongo verify script = %s", verify.Script)
	}

	re := engineSource{Engine: "redis", Database: "0", Host: "127.0.0.1", Port: 6379, Password: "secret"}
	plan, _ = planRestoreCommand("redis", re, file, dir+"/env")
	if !strings.Contains(plan.Script, "cp --") {
		t.Errorf("redis restore script = %s", plan.Script)
	}
	if strings.Contains(plan.Script, "restart") {
		t.Errorf("redis restore must never restart silently: %s", plan.Script)
	}
	verify, _ = planRestoreVerifyCommand("redis", re, dir+"/verify-env")
	if !strings.Contains(verify.Script, "PING") {
		t.Errorf("redis verify script = %s", verify.Script)
	}
}
