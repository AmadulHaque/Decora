package backups

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

type engineSource struct {
	Engine   string
	Database string
	Host     string
	Port     int
	Username string
	Password string
}

type commandPlan struct {
	Script      string
	SecretFiles map[string][]byte
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func envLine(name, value string) string {
	return name + "=" + shellQuote(value) + "\n"
}

func planBackupCommand(job Job, src engineSource, tmpDir, tmpFile string) (commandPlan, error) {
	if job.Type == TypeFiles {
		return planFileBackup(job, tmpDir, tmpFile), nil
	}
	if src.Engine == "" && job.DatabaseRef != nil {
		src.Engine = job.DatabaseRef.Engine
	}
	switch src.Engine {
	case "postgresql", "mysql", "mongodb", "redis":
	default:
		return commandPlan{}, fmt.Errorf("unsupported database engine %q", src.Engine)
	}
	if src.Host == "" {
		src.Host = "127.0.0.1"
	}
	if src.Port == 0 {
		src.Port = defaultPort(src.Engine)
	}
	secret := map[string][]byte{}
	envFile := path.Join(tmpDir, "env")
	prelude := "set -euo pipefail\numask 077\nmkdir -p " + shellQuote(tmpDir) + "\n"
	var sourceEnv string
	switch src.Engine {
	case "postgresql":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("PGPASSWORD", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "pg_dump -Fc" +
			" -h " + shellQuote(src.Host) +
			" -p " + fmt.Sprint(src.Port) +
			" -U " + shellQuote(src.Username) +
			" -d " + shellQuote(src.Database) +
			" -f " + shellQuote(tmpFile)
		return commandPlan{
			Script:      prelude + sourceEnv + cmd + "\n",
			SecretFiles: secret,
		}, nil
	case "mysql":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("MYSQL_PWD", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "mysqldump --single-transaction --routines --triggers" +
			" -h " + shellQuote(src.Host) +
			" -P " + fmt.Sprint(src.Port) +
			" -u " + shellQuote(src.Username) +
			" " + shellQuote(src.Database) +
			" > " + shellQuote(tmpFile)
		return commandPlan{
			Script:      prelude + sourceEnv + cmd + "\n",
			SecretFiles: secret,
		}, nil
	case "mongodb":
		configFile := path.Join(tmpDir, "mongo.yml")
		configArg := ""
		if src.Password != "" {
			secret[configFile] = []byte("password: " + fmt.Sprintf("%q", src.Password) + "\n")
			configArg = " --config " + shellQuote(configFile)
		}
		authUser := ""
		if src.Username != "" {
			authUser = " --username " + shellQuote(src.Username) + " --authenticationDatabase admin"
		}
		cmd := "mongodump --archive=" + shellQuote(tmpFile) + " --gzip" +
			" --host " + shellQuote(src.Host) +
			" --port " + fmt.Sprint(src.Port) +
			" --db " + shellQuote(src.Database) +
			authUser + configArg
		return commandPlan{
			Script:      prelude + cmd + "\n",
			SecretFiles: secret,
		}, nil
	case "redis":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("REDISCLI_AUTH", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "redis-cli" +
			" -h " + shellQuote(src.Host) +
			" -p " + fmt.Sprint(src.Port) +
			" --rdb " + shellQuote(tmpFile)
		return commandPlan{
			Script:      prelude + sourceEnv + cmd + "\n",
			SecretFiles: secret,
		}, nil
	}
	return commandPlan{}, errors.New("unsupported database engine")
}

func sourceFileLines(file string) string {
	q := shellQuote(file)
	return "if [ -f " + q + " ]; then set -a; . " + q + "; set +a; fi\n"
}

func planFileBackup(job Job, tmpDir, tmpFile string) commandPlan {
	src := shellQuote(job.SourcePath)
	flag := "-czf"
	if !job.Compression {
		flag = "-cf"
	}
	var b strings.Builder
	b.WriteString("set -euo pipefail\numask 077\nmkdir -p ")
	b.WriteString(shellQuote(tmpDir))
	b.WriteString("\nif [ ! -d ")
	b.WriteString(src)
	b.WriteString(" ]; then echo 'source folder was not found' >&2; exit 12; fi\n")
	b.WriteString("tar ")
	for _, pattern := range job.ExcludePatterns {
		b.WriteString("--exclude=")
		b.WriteString(shellQuote(pattern))
		b.WriteString(" ")
	}
	b.WriteString(flag)
	b.WriteString(" ")
	b.WriteString(shellQuote(tmpFile))
	b.WriteString(" -C ")
	b.WriteString(src)
	b.WriteString(" .\n")
	return commandPlan{Script: b.String()}
}

// planRestoreCommand builds the engine restore command for phase 5.
func planRestoreCommand(engine string, src engineSource, remoteFile, envFile string) (commandPlan, error) {
	secret := map[string][]byte{}
	prelude := "set -euo pipefail\numask 077\n"
	var sourceEnv string
	switch engine {
	case "postgresql":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("PGPASSWORD", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "pg_restore --clean --if-exists --no-owner" +
			" -h " + shellQuote(src.Host) +
			" -p " + fmt.Sprint(src.Port) +
			" -U " + shellQuote(src.Username) +
			" -d " + shellQuote(src.Database) +
			" " + shellQuote(remoteFile)
		return commandPlan{Script: prelude + sourceEnv + cmd + "\n", SecretFiles: secret}, nil
	case "mysql":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("MYSQL_PWD", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "mysql" +
			" -h " + shellQuote(src.Host) +
			" -P " + fmt.Sprint(src.Port) +
			" -u " + shellQuote(src.Username) +
			" " + shellQuote(src.Database) +
			" < " + shellQuote(remoteFile)
		return commandPlan{Script: prelude + sourceEnv + cmd + "\n", SecretFiles: secret}, nil
	case "mongodb":
		configFile := path.Join(path.Dir(envFile), "mongo-restore.yml")
		configArg := ""
		if src.Password != "" {
			secret[configFile] = []byte("password: " + fmt.Sprintf("%q", src.Password) + "\n")
			configArg = " --config " + shellQuote(configFile)
		}
		authUser := ""
		if src.Username != "" {
			authUser = " --username " + shellQuote(src.Username) + " --authenticationDatabase admin"
		}
		cmd := "mongorestore --archive=" + shellQuote(remoteFile) + " --gzip" +
			" --host " + shellQuote(src.Host) +
			" --port " + fmt.Sprint(src.Port) +
			" --nsInclude " + shellQuote(src.Database+".*") +
			authUser + configArg
		return commandPlan{Script: prelude + cmd + "\n", SecretFiles: secret}, nil
	case "redis":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("REDISCLI_AUTH", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		// Redis is never restarted silently; the RDB is placed for a manual restart.
		cmd := "if [ -d /var/lib/redis ]; then cp -- " + shellQuote(remoteFile) +
			" /var/lib/redis/dump.rdb && chown redis:redis /var/lib/redis/dump.rdb 2>/dev/null || true; else cp -- " +
			shellQuote(remoteFile) + " /tmp/redis-dump.rdb; fi"
		return commandPlan{Script: prelude + sourceEnv + cmd + "\n", SecretFiles: secret}, nil
	default:
		return commandPlan{}, fmt.Errorf("unsupported database engine %q", engine)
	}
}

func planRestoreVerifyCommand(engine string, src engineSource, envFile string) (commandPlan, error) {
	secret := map[string][]byte{}
	prelude := "set -euo pipefail\n"
	var sourceEnv string
	switch engine {
	case "postgresql":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("PGPASSWORD", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "psql -h " + shellQuote(src.Host) + " -p " + fmt.Sprint(src.Port) +
			" -U " + shellQuote(src.Username) + " -d " + shellQuote(src.Database) +
			" -Atc " + shellQuote("SELECT count(*) FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema')")
		return commandPlan{Script: prelude + sourceEnv + cmd + "\n", SecretFiles: secret}, nil
	case "mysql":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("MYSQL_PWD", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "mysql -h " + shellQuote(src.Host) + " -P " + fmt.Sprint(src.Port) +
			" -u " + shellQuote(src.Username) + " -N -B -e " +
			shellQuote("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()") +
			" " + shellQuote(src.Database)
		return commandPlan{Script: prelude + sourceEnv + cmd + "\n", SecretFiles: secret}, nil
	case "mongodb":
		configFile := path.Join(path.Dir(envFile), "mongo-verify.yml")
		configArg := ""
		if src.Password != "" {
			secret[configFile] = []byte("password: " + fmt.Sprintf("%q", src.Password) + "\n")
			configArg = " --config " + shellQuote(configFile)
		}
		cmd := "mongosh --quiet --host " + shellQuote(src.Host) + " --port " + fmt.Sprint(src.Port) +
			" --eval " + shellQuote("db.getSiblingDB("+fmt.Sprintf("%q", src.Database)+").stats().collections") + configArg
		return commandPlan{Script: prelude + cmd + "\n", SecretFiles: secret}, nil
	case "redis":
		if src.Password != "" {
			secret[envFile] = []byte(envLine("REDISCLI_AUTH", src.Password))
			sourceEnv = sourceFileLines(envFile)
		}
		cmd := "redis-cli -h " + shellQuote(src.Host) + " -p " + fmt.Sprint(src.Port) + " PING"
		return commandPlan{Script: prelude + sourceEnv + cmd + "\n", SecretFiles: secret}, nil
	default:
		return commandPlan{}, fmt.Errorf("unsupported database engine %q", engine)
	}
}
