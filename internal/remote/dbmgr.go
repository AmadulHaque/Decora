package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type DatabaseEngine struct {
	Engine      string `json:"engine"`
	Label       string `json:"label"`
	Version     string `json:"version"`
	Service     string `json:"service"`
	Package     string `json:"package"`
	Client      string `json:"client"`
	Installed   bool   `json:"installed"`
	Active      bool   `json:"active"`
	BootEnabled bool   `json:"bootEnabled"`
	BootState   string `json:"bootState"`
}

type DatabaseEntry struct {
	Name     string `json:"name"`
	Size     string `json:"size"`
	Owner    string `json:"owner"`
	Encoding string `json:"encoding"`
	System   bool   `json:"system"`
}

type DatabaseUser struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Login  bool   `json:"login"`
	System bool   `json:"system"`
}

type DatabasesStatus struct {
	Engine      string           `json:"engine"`
	Engines     []DatabaseEngine `json:"engines"`
	Databases   []DatabaseEntry  `json:"databases"`
	Users       []DatabaseUser   `json:"users"`
	ServerIP    string           `json:"serverIp"`
	Message     string           `json:"message"`
	LogPaths    []string         `json:"logPaths"`
	ConfigFiles []string         `json:"configFiles"`
}

type CreateDatabaseInput struct {
	Engine   string `json:"engine"`
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	Encoding string `json:"encoding"`
}

type CreateDatabaseUserInput struct {
	Engine   string `json:"engine"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type GrantDatabaseInput struct {
	Engine     string `json:"engine"`
	Database   string `json:"database"`
	User       string `json:"user"`
	Privileges string `json:"privileges"`
}

type CreateDatabaseAndUserInput struct {
	Engine   string `json:"engine"`
	Database string `json:"database"`
	User     string `json:"user"`
	Password string `json:"password"`
	Owner    string `json:"owner"`
	Encoding string `json:"encoding"`
}

type dbEngineSpec struct {
	engine      string
	label       string
	service     string
	packageName string
	client      string
	writeable   bool
}

var dbEngineOrder = []string{"postgresql", "mysql", "mongodb", "redis"}

var dbEngineSpecs = map[string]dbEngineSpec{
	"postgresql": {"postgresql", "PostgreSQL", "postgresql", "postgresql", "psql", true},
	"mysql":      {"mysql", "MySQL / MariaDB", "mysql", "mariadb-server", "mysql", true},
	"mongodb":    {"mongodb", "MongoDB", "mongod", "mongodb-org", "mongosh", false},
	"redis":      {"redis", "Redis", "redis-server", "redis-server", "redis-cli", false},
}

type dbInstallVariant struct {
	ID      string
	Label   string
	Package string
	Service string
}

var dbInstallVariants = map[string][]dbInstallVariant{
	"postgresql": {
		{ID: "postgresql", Label: "PostgreSQL", Package: "postgresql", Service: "postgresql"},
	},
	"mysql": {
		{ID: "mysql", Label: "MySQL", Package: "mysql-server", Service: "mysql"},
		{ID: "mariadb", Label: "MariaDB", Package: "mariadb-server", Service: "mariadb"},
	},
	"mongodb": {
		{ID: "mongodb", Label: "MongoDB", Package: "mongodb-org", Service: "mongod"},
	},
	"redis": {
		{ID: "redis", Label: "Redis", Package: "redis-server", Service: "redis-server"},
	},
}

func dbVariant(engine, id string) (dbInstallVariant, bool) {
	for _, variant := range dbInstallVariants[strings.ToLower(strings.TrimSpace(engine))] {
		if variant.ID == strings.ToLower(strings.TrimSpace(id)) {
			return variant, true
		}
	}
	return dbInstallVariant{}, false
}

var (
	safeDBName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}$`)
	safeDBUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}$`)
	safeDBHost = regexp.MustCompile(`^[A-Za-z0-9_.:%-]{1,255}$`)
	safeEnc    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	safeRedis  = regexp.MustCompile(`^[A-Za-z0-9_.:@/*?\[\]-]{1,128}$`)

	pgVersionRe    = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)+)`)
	redisVersionRe = regexp.MustCompile(`v=([0-9]+(?:\.[0-9]+)+)`)
)

func dbSpec(engine string) (dbEngineSpec, bool) {
	spec, ok := dbEngineSpecs[strings.ToLower(strings.TrimSpace(engine))]
	return spec, ok
}

func engineLabel(engine string) string {
	if spec, ok := dbSpec(engine); ok {
		return spec.label
	}
	return engine
}

func databaseStatusScript(engine string) string {
	spec, _ := dbSpec(engine)
	var b strings.Builder
	b.WriteString(`printf 'IP\t%s\n' "$(hostname -I 2>/dev/null | awk '{print $1}')"` + "\n")
	b.WriteString(`if command -v psql >/dev/null 2>&1 || systemctl cat postgresql.service >/dev/null 2>&1; then
  printf 'ENGINE\tpostgresql\t%s\t%s\t%s\tpostgresql\n' "$(psql --version 2>/dev/null | head -1)" "$(systemctl is-active postgresql 2>/dev/null)" "$(systemctl is-enabled postgresql 2>/dev/null)"
fi
`)
	b.WriteString(`if command -v mysql >/dev/null 2>&1 || command -v mariadb >/dev/null 2>&1 || systemctl cat mysql.service >/dev/null 2>&1 || systemctl cat mariadb.service >/dev/null 2>&1; then
  SVC=mysql
  systemctl cat mariadb.service >/dev/null 2>&1 && SVC=mariadb
  printf 'ENGINE\tmysql\t%s\t%s\t%s\t%s\n' "$( (mysql --version 2>/dev/null || mariadb --version 2>/dev/null) | head -1)" "$(systemctl is-active "$SVC" 2>/dev/null)" "$(systemctl is-enabled "$SVC" 2>/dev/null)" "$SVC"
fi
`)
	b.WriteString(`if command -v mongosh >/dev/null 2>&1 || command -v mongo >/dev/null 2>&1 || systemctl cat mongod.service >/dev/null 2>&1; then
  printf 'ENGINE\tmongodb\t%s\t%s\t%s\tmongod\n' "$( (mongosh --version 2>/dev/null || mongo --version 2>/dev/null) | head -1)" "$(systemctl is-active mongod 2>/dev/null)" "$(systemctl is-enabled mongod 2>/dev/null)"
fi
`)
	b.WriteString(`if command -v redis-cli >/dev/null 2>&1 || command -v redis-server >/dev/null 2>&1 || systemctl cat redis-server.service >/dev/null 2>&1; then
  printf 'ENGINE\tredis\t%s\t%s\t%s\tredis-server\n' "$(redis-server --version 2>/dev/null | head -1)" "$(systemctl is-active redis-server 2>/dev/null)" "$(systemctl is-enabled redis-server 2>/dev/null)"
fi
`)
	b.WriteString(databaseListScript(engine, spec))
	return b.String()
}

func databaseListScript(engine string, spec dbEngineSpec) string {
	switch engine {
	case "postgresql":
		pgDB := `SELECT datname, pg_size_pretty(pg_database_size(datname)), pg_get_userbyid(datdba), pg_encoding_to_char(encoding) FROM pg_database WHERE datallowconn ORDER BY datname`
		pgUsers := `SELECT rolname, CASE WHEN rolsuper THEN 'superuser' WHEN rolcanlogin THEN 'login' ELSE 'role' END FROM pg_roles WHERE rolname NOT LIKE 'pg_%' ORDER BY rolname`
		return `if command -v psql >/dev/null 2>&1; then
  if [ "$(id -u)" = "0" ] && command -v runuser >/dev/null 2>&1; then
    runuser -u postgres -- psql -tA -F "|" -c "` + pgDB + `" 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'DB\t%s\n' "$row"; done
    runuser -u postgres -- psql -tA -F "|" -c "` + pgUsers + `" 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'USER\t%s\n' "$row"; done
  elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then
    sudo -n -u postgres psql -tA -F "|" -c "` + pgDB + `" 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'DB\t%s\n' "$row"; done
    sudo -n -u postgres psql -tA -F "|" -c "` + pgUsers + `" 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'USER\t%s\n' "$row"; done
  fi
  for f in /var/log/postgresql/*.log; do [ -f "$f" ] && printf 'LOG\t%s\n' "$f"; done
  for f in /etc/postgresql/*/main/postgresql.conf /etc/postgresql/*/main/pg_hba.conf; do [ -f "$f" ] && printf 'CONF\t%s\n' "$f"; done
fi`
	case "mysql":
		myDB := `SELECT s.SCHEMA_NAME, COALESCE(ROUND(SUM(t.DATA_LENGTH+t.INDEX_LENGTH)/1024/1024,1),0), s.DEFAULT_CHARACTER_SET_NAME FROM information_schema.SCHEMATA s LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = s.SCHEMA_NAME GROUP BY s.SCHEMA_NAME, s.DEFAULT_CHARACTER_SET_NAME ORDER BY s.SCHEMA_NAME`
		myUsers := `SELECT CONCAT(User,'@',Host), IF(Super_priv='Y','superuser','login') FROM mysql.user ORDER BY User, Host`
		return `if command -v mysql >/dev/null 2>&1 || command -v mariadb >/dev/null 2>&1; then
` + sudoMaybePreamble + `  MYSQLBIN=$(command -v mysql || command -v mariadb)
  printf '%s' ` + quote(myDB) + ` | $SUDO "$MYSQLBIN" -N -B 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'DB\t%s\n' "$row"; done
  printf '%s' ` + quote(myUsers) + ` | $SUDO "$MYSQLBIN" -N -B 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'USER\t%s\n' "$row"; done
  for f in /var/log/mysql/error.log /var/log/mysqld.log; do [ -f "$f" ] && printf 'LOG\t%s\n' "$f"; done
  for f in /etc/mysql/my.cnf /etc/mysql/mysql.conf.d/mysqld.cnf /etc/my.cnf; do [ -f "$f" ] && printf 'CONF\t%s\n' "$f"; done
fi`
	case "mongodb":
		mongoDB := `db.adminCommand({listDatabases:1}).databases.forEach(function(d){print(d.name+"|"+d.sizeOnDisk+"|")})`
		mongoUsers := `db.getSiblingDB("admin").system.users.find({},{user:1}).forEach(function(u){print(u.user+"|login|")})`
		return `if command -v mongosh >/dev/null 2>&1 || command -v mongo >/dev/null 2>&1; then
  MONGOBIN=$(command -v mongosh || command -v mongo)
  "$MONGOBIN" --quiet --eval ` + quote(mongoDB) + ` 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'DB\t%s\n' "$row"; done
  "$MONGOBIN" --quiet --eval ` + quote(mongoUsers) + ` 2>/dev/null | while IFS= read -r row; do [ -n "$row" ] && printf 'USER\t%s\n' "$row"; done
  for f in /var/log/mongodb/mongod.log; do [ -f "$f" ] && printf 'LOG\t%s\n' "$f"; done
  for f in /etc/mongod.conf; do [ -f "$f" ] && printf 'CONF\t%s\n' "$f"; done
fi`
	case "redis":
		return `if command -v redis-cli >/dev/null 2>&1; then
  redis-cli INFO keyspace 2>/dev/null | grep '^db' | while IFS= read -r row; do [ -n "$row" ] && printf 'DB\t%s\n' "$row"; done
  redis-cli ACL LIST 2>/dev/null | while IFS= read -r row; do
    name=$(printf '%s' "$row" | awk '{print $2}')
    [ -n "$name" ] && printf 'USER\t%s|%s\n' "$name" "$row"
  done
  for f in /var/log/redis/redis-server.log /var/log/redis/redis.log; do [ -f "$f" ] && printf 'LOG\t%s\n' "$f"; done
  for f in /etc/redis/redis.conf; do [ -f "$f" ] && printf 'CONF\t%s\n' "$f"; done
fi`
	}
	return ""
}

func (s *Service) DatabasesStatus(ctx context.Context, serverID, engine string) (DatabasesStatus, error) {
	engine = strings.ToLower(strings.TrimSpace(engine))
	spec, ok := dbSpec(engine)
	if !ok {
		return DatabasesStatus{}, fmt.Errorf("unknown database engine %q", engine)
	}
	out, _, err := s.run(ctx, serverID, databaseStatusScript(engine))
	if err != nil {
		return DatabasesStatus{}, err
	}
	status := parseDatabasesStatus(out, engine)
	if !databaseInstalled(status.Engines, engine) {
		status.Message = spec.label + " is not installed on this server."
	}
	return status, nil
}

func parseDatabasesStatus(out, selected string) DatabasesStatus {
	status := DatabasesStatus{
		Engine:      selected,
		Engines:     []DatabaseEngine{},
		Databases:   []DatabaseEntry{},
		Users:       []DatabaseUser{},
		LogPaths:    []string{},
		ConfigFiles: []string{},
	}
	seen := map[string]DatabaseEngine{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "IP\t"):
			status.ServerIP = strings.TrimSpace(strings.TrimPrefix(line, "IP\t"))
		case strings.HasPrefix(line, "ENGINE\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 5 {
				engine := fields[1]
				spec, _ := dbSpec(engine)
				service := spec.service
				if len(fields) >= 6 && strings.TrimSpace(fields[5]) != "" {
					service = strings.TrimSpace(fields[5])
				}
				active := strings.TrimSpace(fields[3]) == "active"
				enabled := strings.TrimSpace(fields[4])
				label := spec.label
				packageName := spec.packageName
				if engine == "mysql" {
					switch strings.ToLower(service) {
					case "mariadb":
						label = "MariaDB"
						packageName = "mariadb-server"
					case "mysql":
						label = "MySQL"
						packageName = "mysql-server"
					}
				}
				seen[engine] = DatabaseEngine{
					Engine:      engine,
					Label:       label,
					Version:     normalizeDBVersion(engine, fields[2]),
					Service:     service,
					Package:     packageName,
					Client:      spec.client,
					Installed:   true,
					Active:      active,
					BootEnabled: enabled == "enabled" || enabled == "enabled-runtime",
					BootState:   enabled,
				}
			}
		case strings.HasPrefix(line, "DB\t"):
			entry := parseDatabaseEntry(selected, strings.TrimPrefix(line, "DB\t"))
			if entry.Name != "" {
				status.Databases = append(status.Databases, entry)
			}
		case strings.HasPrefix(line, "USER\t"):
			user := parseDatabaseUser(selected, strings.TrimPrefix(line, "USER\t"))
			if user.Name != "" {
				status.Users = append(status.Users, user)
			}
		case strings.HasPrefix(line, "LOG\t"):
			status.LogPaths = append(status.LogPaths, strings.TrimSpace(strings.TrimPrefix(line, "LOG\t")))
		case strings.HasPrefix(line, "CONF\t"):
			status.ConfigFiles = append(status.ConfigFiles, strings.TrimSpace(strings.TrimPrefix(line, "CONF\t")))
		}
	}
	for _, engine := range dbEngineOrder {
		if entry, ok := seen[engine]; ok {
			status.Engines = append(status.Engines, entry)
			continue
		}
		spec, _ := dbSpec(engine)
		status.Engines = append(status.Engines, DatabaseEngine{
			Engine: engine, Label: spec.label, Service: spec.service, Package: spec.packageName, Client: spec.client,
		})
	}
	return status
}

func normalizeDBVersion(engine, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	switch engine {
	case "postgresql":
		if m := pgVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			return m[1]
		}
	case "mysql":
		if i := strings.Index(raw, "Distrib "); i >= 0 {
			raw = raw[i+8:]
		}
		if m := pgVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			return m[1]
		}
	case "mongodb":
		return strings.TrimSpace(strings.Split(raw, "\n")[0])
	case "redis":
		if m := redisVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			return m[1]
		}
	}
	if len(raw) > 80 {
		return raw[:80]
	}
	return raw
}

func parseDatabaseEntry(engine, row string) DatabaseEntry {
	if engine == "redis" {
		name := row
		size := ""
		if i := strings.Index(row, ":"); i > 0 {
			name = row[:i]
			for _, part := range strings.Split(row[i+1:], ",") {
				if strings.HasPrefix(part, "keys=") {
					size = strings.TrimPrefix(part, "keys=") + " keys"
				}
			}
		}
		return DatabaseEntry{Name: name, Size: size, System: name == "db0"}
	}
	fields := strings.Split(row, "|")
	for len(fields) < 4 {
		fields = append(fields, "")
	}
	entry := DatabaseEntry{
		Name:     strings.TrimSpace(fields[0]),
		Size:     strings.TrimSpace(fields[1]),
		Owner:    strings.TrimSpace(fields[2]),
		Encoding: strings.TrimSpace(fields[3]),
	}
	if entry.Size != "" && !strings.Contains(entry.Size, " ") && engine == "mongodb" {
		entry.Size = humanBytesString(entry.Size)
	}
	if entry.Size != "" && engine == "mysql" {
		entry.Size += " MB"
	}
	entry.System = systemDatabase(engine, entry.Name)
	return entry
}

func parseDatabaseUser(engine, row string) DatabaseUser {
	fields := strings.SplitN(row, "|", 2)
	user := DatabaseUser{Name: strings.TrimSpace(fields[0])}
	if len(fields) > 1 {
		user.Role = strings.TrimSpace(fields[1])
	}
	if user.Role == "" {
		user.Role = "login"
	}
	user.Login = user.Role != "role"
	user.System = systemDatabaseUser(engine, user.Name)
	return user
}

func humanBytesString(raw string) string {
	var n uint64
	for _, r := range raw {
		if r < '0' || r > '9' {
			return raw
		}
		n = n*10 + uint64(r-'0')
	}
	return humanBytes(n)
}

func systemDatabase(engine, name string) bool {
	switch engine {
	case "postgresql":
		return name == "postgres" || strings.HasPrefix(name, "template")
	case "mysql":
		switch name {
		case "mysql", "information_schema", "performance_schema", "sys":
			return true
		}
	case "mongodb":
		switch name {
		case "admin", "local", "config":
			return true
		}
	}
	return false
}

func systemDatabaseUser(engine, name string) bool {
	base := name
	if i := strings.Index(base, "@"); i > 0 {
		base = base[:i]
	}
	switch engine {
	case "postgresql", "mongodb":
		return base == "postgres" || base == "admin"
	case "mysql":
		switch base {
		case "root", "mysql.sys", "mysql.session", "mysql.infoschema", "debian-sys-maint", "mariadb.sys":
			return true
		}
	case "redis":
		return base == "default"
	}
	return false
}

func databaseInstalled(engines []DatabaseEngine, engine string) bool {
	for _, entry := range engines {
		if entry.Engine == engine {
			return entry.Installed
		}
	}
	return false
}

func buildDatabaseAction(engine, action string) (script, message string, err error) {
	spec, ok := dbSpec(engine)
	if !ok {
		return "", "", fmt.Errorf("unknown database engine %q", engine)
	}
	raw := strings.ToLower(strings.TrimSpace(action))
	base := raw
	variantID := ""
	if i := strings.Index(raw, ":"); i >= 0 {
		base = raw[:i]
		variantID = strings.TrimSpace(raw[i+1:])
	}
	switch base {
	case "install", "uninstall":
		label := spec.label
		packageName := spec.packageName
		if variantID != "" {
			variant, ok := dbVariant(engine, variantID)
			if !ok {
				return "", "", fmt.Errorf("unknown database installer %q for %s", variantID, engine)
			}
			label = variant.Label
			packageName = variant.Package
		}
		body, buildErr := packageManagerScript(base, packageName)
		if buildErr != nil {
			return "", "", buildErr
		}
		past := map[string]string{"install": "installed", "uninstall": "removed"}[base]
		return sudoPreamble + body, label + " " + past, nil
	case "restart", "start", "stop", "enable", "disable":
		service := spec.service
		if variantID != "" {
			variant, ok := dbVariant(engine, variantID)
			if !ok {
				return "", "", fmt.Errorf("unknown database variant %q for %s", variantID, engine)
			}
			service = variant.Service
		}
		return dbControlScript(base, service)
	default:
		return "", "", fmt.Errorf("unknown action %q", action)
	}
}

func (s *Service) DatabaseAction(ctx context.Context, serverID, engine, action string) (SystemActionResult, error) {
	script, message, err := buildDatabaseAction(engine, action)
	if err != nil {
		return SystemActionResult{}, err
	}
	return s.runSystemAction(ctx, serverID, script, message)
}

func dbControlScript(action, service string) (string, string, error) {
	if !safeServiceName.MatchString(service) {
		return "", "", fmt.Errorf("invalid service name %q", service)
	}
	past := map[string]string{"restart": "Restarted", "start": "Started", "stop": "Stopped", "enable": "Enabled", "disable": "Disabled"}[action]
	if action == "enable" || action == "disable" {
		script := sudoPreamble + fmt.Sprintf(`SVC=%s
if [ "$SVC" = "mysql" ] && ! systemctl cat mysql.service >/dev/null 2>&1 && systemctl cat mariadb.service >/dev/null 2>&1; then SVC=mariadb; fi
$SUDO systemctl %s "$SVC"
echo %s`, quote(service), action, quote(past+" "+service))
		return script, past + " " + service, nil
	}
	script := sudoPreamble + fmt.Sprintf(`SVC=%s
if [ "$SVC" = "mysql" ] && ! systemctl cat mysql.service >/dev/null 2>&1 && systemctl cat mariadb.service >/dev/null 2>&1; then SVC=mariadb; fi
if $SUDO systemctl %s "$SVC" 2>/dev/null; then :; else $SUDO service "$SVC" %s; fi
echo %s`, quote(service), action, action, quote(past+" "+service))
	return script, past + " " + service, nil
}

func (s *Service) runSystemAction(ctx context.Context, serverID, script, message string) (SystemActionResult, error) {
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return SystemActionResult{}, err
	}
	result := SystemActionResult{Output: strings.TrimSpace(out), Message: message, ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func (s *Service) DatabaseConsole(ctx context.Context, serverID, engine, database, statement string) (SystemActionResult, error) {
	spec, ok := dbSpec(engine)
	if !ok {
		return SystemActionResult{}, fmt.Errorf("unknown database engine %q", engine)
	}
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return SystemActionResult{}, errors.New("enter a statement")
	}
	if len(statement) > 100000 {
		return SystemActionResult{}, errors.New("the statement is too large")
	}
	database = strings.TrimSpace(database)

	var script string
	switch engine {
	case "postgresql":
		if database == "" {
			database = "postgres"
		}
		if !safeDBName.MatchString(database) {
			return SystemActionResult{}, fmt.Errorf("invalid database name %q", database)
		}
		script = pgPipeScript(ensureSemicolon(statement), database)
	case "mysql":
		if database != "" && !safeDBName.MatchString(database) {
			return SystemActionResult{}, fmt.Errorf("invalid database name %q", database)
		}
		script = myPipeScript(ensureSemicolon(statement), database)
	case "mongodb":
		uri := "mongodb://127.0.0.1"
		if database != "" {
			if !safeDBName.MatchString(database) {
				return SystemActionResult{}, fmt.Errorf("invalid database name %q", database)
			}
			uri += "/" + database
		}
		script = `MONGOBIN=$(command -v mongosh || command -v mongo); "$MONGOBIN" --quiet ` + quote(uri) + ` --eval ` + quote(statement)
	case "redis":
		parts := []string{"redis-cli"}
		for _, token := range strings.Fields(statement) {
			if !safeRedis.MatchString(token) {
				return SystemActionResult{}, fmt.Errorf("unsupported redis argument %q", token)
			}
			parts = append(parts, quote(token))
		}
		script = strings.Join(parts, " ")
	default:
		return SystemActionResult{}, fmt.Errorf("console is not available for %s", spec.label)
	}
	return s.runSystemAction(ctx, serverID, script, "Query executed")
}

func ensureSemicolon(statement string) string {
	statement = strings.TrimSpace(statement)
	if !strings.HasSuffix(statement, ";") {
		statement += ";"
	}
	return statement
}

func pgPipeScript(sql, database string) string {
	return `printf '%s' ` + quote(sql) + ` | ( if [ "$(id -u)" = "0" ] && command -v runuser >/dev/null 2>&1; then runuser -u postgres -- psql -v ON_ERROR_STOP=1 -d ` + quote(database) + ` -tA; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then sudo -n -u postgres psql -v ON_ERROR_STOP=1 -d ` + quote(database) + ` -tA; else psql -v ON_ERROR_STOP=1 -d ` + quote(database) + ` -tA; fi )`
}

func myPipeScript(sql, database string) string {
	script := sudoMaybePreamble + `MYSQLBIN=$(command -v mysql || command -v mariadb)
if [ -z "$MYSQLBIN" ]; then echo "MySQL client not found." >&2; exit 1; fi
printf '%s' ` + quote(sql) + ` | $SUDO "$MYSQLBIN" -N -B`
	if database != "" {
		script += " " + quote(database)
	}
	return script
}

func pgExecScript(sql string) string {
	return `( if [ "$(id -u)" = "0" ] && command -v runuser >/dev/null 2>&1; then runuser -u postgres -- psql -v ON_ERROR_STOP=1 -tA -c ` + quote(sql) + `; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then sudo -n -u postgres psql -v ON_ERROR_STOP=1 -tA -c ` + quote(sql) + `; else psql -v ON_ERROR_STOP=1 -tA -c ` + quote(sql) + `; fi )`
}

func pgExecScriptIn(sql, database string) string {
	if database == "" {
		database = "postgres"
	}
	return `( if [ "$(id -u)" = "0" ] && command -v runuser >/dev/null 2>&1; then runuser -u postgres -- psql -v ON_ERROR_STOP=1 -d ` + quote(database) + ` -tA -c ` + quote(sql) + `; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then sudo -n -u postgres psql -v ON_ERROR_STOP=1 -d ` + quote(database) + ` -tA -c ` + quote(sql) + `; else psql -v ON_ERROR_STOP=1 -d ` + quote(database) + ` -tA -c ` + quote(sql) + `; fi )`
}

func myExecScript(sql string) string {
	return sudoMaybePreamble + `MYSQLBIN=$(command -v mysql || command -v mariadb)
if [ -z "$MYSQLBIN" ]; then echo "MySQL client not found." >&2; exit 1; fi
$SUDO "$MYSQLBIN" -N -B -e ` + quote(sql)
}

func (s *Service) DatabaseLogs(ctx context.Context, serverID, engine string) (string, error) {
	spec, ok := dbSpec(engine)
	if !ok {
		return "", fmt.Errorf("unknown database engine %q", engine)
	}
	script := sudoMaybePreamble
	switch engine {
	case "postgresql":
		script += `f=$(ls -1t /var/log/postgresql/*.log 2>/dev/null | head -1)
if [ -n "$f" ]; then $SUDO tail -n 300 "$f" 2>&1; else journalctl -u postgresql -n 300 --no-pager 2>&1 | tail -n 300; fi`
	case "mysql":
		script += `f=$(ls -1t /var/log/mysql/error.log /var/log/mysqld.log 2>/dev/null | head -1)
if [ -n "$f" ]; then $SUDO tail -n 300 "$f" 2>&1; else journalctl -u ` + quote(spec.service) + ` -n 300 --no-pager 2>&1 | tail -n 300; fi`
	case "mongodb":
		script += `f=/var/log/mongodb/mongod.log
if [ -f "$f" ]; then $SUDO tail -n 300 "$f" 2>&1; else journalctl -u mongod -n 300 --no-pager 2>&1 | tail -n 300; fi`
	case "redis":
		script += `f=/var/log/redis/redis-server.log
if [ -f "$f" ]; then $SUDO tail -n 300 "$f" 2>&1; else journalctl -u redis-server -n 300 --no-pager 2>&1 | tail -n 300; fi`
	}
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "No log output yet.", nil
	}
	return out, nil
}

func (s *Service) DatabaseUserGrants(ctx context.Context, serverID, engine, user string) (string, error) {
	if !safeDBUser.MatchString(user) && !strings.Contains(user, "@") {
		return "", fmt.Errorf("invalid user name %q", user)
	}
	var script string
	switch engine {
	case "postgresql":
		sql := "SELECT rolname, rolsuper, rolcanlogin, rolcreatedb, rolcreaterole FROM pg_roles WHERE rolname = " + sqlLiteral(user) + ";\n" +
			"SELECT grantee, table_schema, table_name, privilege_type FROM information_schema.role_table_grants WHERE grantee = " + sqlLiteral(user) + ";"
		script = pgPipeScript(sql, "postgres")
	case "mysql":
		mysqlUser, host := splitMySQLUser(user)
		if !safeDBUser.MatchString(mysqlUser) || !safeDBHost.MatchString(host) {
			return "", fmt.Errorf("invalid mysql user %q", user)
		}
		script = myExecScript("SHOW GRANTS FOR " + sqlLiteral(mysqlUser) + "@" + sqlLiteral(host))
	default:
		return "", fmt.Errorf("grants are not available for %s", engineLabel(engine))
	}
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if code != 0 {
		return out, errors.New(outputTail(out))
	}
	if out == "" {
		return "No grants found.", nil
	}
	return out, nil
}

func validatePassword(password string) error {
	if len(password) > 256 {
		return errors.New("the password is too long")
	}
	if strings.ContainsAny(password, "\r\n\x00") {
		return errors.New("the password cannot contain newlines")
	}
	return nil
}

func sqlLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func pgIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func myIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func splitMySQLUser(name string) (string, string) {
	if i := strings.LastIndex(name, "@"); i > 0 {
		return name[:i], name[i+1:]
	}
	return name, "%"
}

func (s *Service) CreateDatabase(ctx context.Context, serverID string, in CreateDatabaseInput) (SystemActionResult, error) {
	engine := strings.ToLower(strings.TrimSpace(in.Engine))
	in.Name = strings.TrimSpace(in.Name)
	if !safeDBName.MatchString(in.Name) {
		return SystemActionResult{}, errors.New("enter a valid database name")
	}
	switch engine {
	case "postgresql":
		owner := strings.TrimSpace(in.Owner)
		if owner == "" {
			owner = "postgres"
		}
		if !safeDBUser.MatchString(owner) {
			return SystemActionResult{}, errors.New("enter a valid owner")
		}
		encoding := strings.TrimSpace(in.Encoding)
		if encoding == "" {
			encoding = "UTF8"
		}
		if !safeEnc.MatchString(encoding) {
			return SystemActionResult{}, errors.New("enter a valid encoding")
		}
		sql := "CREATE DATABASE " + pgIdent(in.Name) + " OWNER " + pgIdent(owner) + " ENCODING " + sqlLiteral(encoding) + ";"
		return s.runSystemAction(ctx, serverID, pgExecScript(sql), "Database "+in.Name+" created")
	case "mysql":
		encoding := strings.TrimSpace(in.Encoding)
		if encoding == "" {
			encoding = "utf8mb4"
		}
		if !safeEnc.MatchString(encoding) {
			return SystemActionResult{}, errors.New("enter a valid character set")
		}
		sql := "CREATE DATABASE " + myIdent(in.Name) + " CHARACTER SET " + encoding + ";"
		return s.runSystemAction(ctx, serverID, myExecScript(sql), "Database "+in.Name+" created")
	case "mongodb":
		sql := `db.getSiblingDB(` + jsString(in.Name) + `).createCollection("_bootstrap")`
		script := `mongosh --quiet --eval ` + quote(sql)
		return s.runSystemAction(ctx, serverID, script, "Database "+in.Name+" created")
	default:
		return SystemActionResult{}, fmt.Errorf("creating databases is not supported for %s", engineLabel(engine))
	}
}

func (s *Service) DeleteDatabase(ctx context.Context, serverID, engine, name string) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	if !safeDBName.MatchString(name) {
		return SystemActionResult{}, errors.New("enter a valid database name")
	}
	engine = strings.ToLower(strings.TrimSpace(engine))
	switch engine {
	case "postgresql":
		return s.runSystemAction(ctx, serverID, pgExecScript("DROP DATABASE "+pgIdent(name)+";"), "Database "+name+" deleted")
	case "mysql":
		return s.runSystemAction(ctx, serverID, myExecScript("DROP DATABASE "+myIdent(name)+";"), "Database "+name+" deleted")
	case "mongodb":
		script := `mongosh --quiet --eval ` + quote(`db.getSiblingDB(`+jsString(name)+`).dropDatabase()`)
		return s.runSystemAction(ctx, serverID, script, "Database "+name+" deleted")
	default:
		return SystemActionResult{}, fmt.Errorf("deleting databases is not supported for %s", engineLabel(engine))
	}
}

func (s *Service) CreateDatabaseUser(ctx context.Context, serverID string, in CreateDatabaseUserInput) (SystemActionResult, error) {
	engine := strings.ToLower(strings.TrimSpace(in.Engine))
	in.Name = strings.TrimSpace(in.Name)
	if !safeDBUser.MatchString(in.Name) {
		return SystemActionResult{}, errors.New("enter a valid user name")
	}
	if err := validatePassword(in.Password); err != nil {
		return SystemActionResult{}, err
	}
	role := strings.ToLower(strings.TrimSpace(in.Role))
	switch engine {
	case "postgresql":
		sql := "CREATE ROLE " + pgIdent(in.Name) + " LOGIN PASSWORD " + sqlLiteral(in.Password) + ";"
		if role == "superuser" {
			sql = "CREATE ROLE " + pgIdent(in.Name) + " LOGIN SUPERUSER PASSWORD " + sqlLiteral(in.Password) + ";"
		}
		return s.runSystemAction(ctx, serverID, pgExecScript(sql), "User "+in.Name+" created")
	case "mysql":
		sql := "CREATE USER " + sqlLiteral(in.Name) + "@'%' IDENTIFIED BY " + sqlLiteral(in.Password) + ";"
		if role == "superuser" {
			sql += " GRANT ALL PRIVILEGES ON *.* TO " + sqlLiteral(in.Name) + "@'%' WITH GRANT OPTION;"
		}
		return s.runSystemAction(ctx, serverID, myExecScript(sql), "User "+in.Name+" created")
	case "mongodb":
		roles := `[{role:"readWrite",db:"admin"}]`
		if role == "superuser" {
			roles = `[{role:"root",db:"admin"}]`
		}
		sql := `db.getSiblingDB("admin").createUser({user:` + jsString(in.Name) + `,pwd:` + jsString(in.Password) + `,roles:` + roles + `})`
		return s.runSystemAction(ctx, serverID, `mongosh --quiet --eval `+quote(sql), "User "+in.Name+" created")
	default:
		return SystemActionResult{}, fmt.Errorf("creating users is not supported for %s", engineLabel(engine))
	}
}

func (s *Service) DeleteDatabaseUser(ctx context.Context, serverID, engine, name string) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	engine = strings.ToLower(strings.TrimSpace(engine))
	switch engine {
	case "postgresql":
		if !safeDBUser.MatchString(name) {
			return SystemActionResult{}, errors.New("enter a valid user name")
		}
		return s.runSystemAction(ctx, serverID, pgExecScript("DROP ROLE "+pgIdent(name)+";"), "User "+name+" deleted")
	case "mysql":
		user, host := splitMySQLUser(name)
		if !safeDBUser.MatchString(user) || !safeDBHost.MatchString(host) {
			return SystemActionResult{}, errors.New("enter a valid user name")
		}
		return s.runSystemAction(ctx, serverID, myExecScript("DROP USER "+sqlLiteral(user)+"@"+sqlLiteral(host)+";"), "User "+name+" deleted")
	case "mongodb":
		if !safeDBUser.MatchString(name) {
			return SystemActionResult{}, errors.New("enter a valid user name")
		}
		return s.runSystemAction(ctx, serverID, `mongosh --quiet --eval `+quote(`db.getSiblingDB("admin").dropUser(`+jsString(name)+`)`), "User "+name+" deleted")
	default:
		return SystemActionResult{}, fmt.Errorf("deleting users is not supported for %s", engineLabel(engine))
	}
}

func (s *Service) SetDatabaseUserPassword(ctx context.Context, serverID, engine, user, password string) (SystemActionResult, error) {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if err := validatePassword(password); err != nil {
		return SystemActionResult{}, err
	}
	switch engine {
	case "postgresql":
		if !safeDBUser.MatchString(user) {
			return SystemActionResult{}, errors.New("enter a valid user name")
		}
		return s.runSystemAction(ctx, serverID, pgExecScript("ALTER ROLE "+pgIdent(user)+" PASSWORD "+sqlLiteral(password)+";"), "Password updated for "+user)
	case "mysql":
		u, host := splitMySQLUser(user)
		if !safeDBUser.MatchString(u) || !safeDBHost.MatchString(host) {
			return SystemActionResult{}, errors.New("enter a valid user name")
		}
		return s.runSystemAction(ctx, serverID, myExecScript("ALTER USER "+sqlLiteral(u)+"@"+sqlLiteral(host)+" IDENTIFIED BY "+sqlLiteral(password)+";"), "Password updated for "+user)
	case "mongodb":
		if !safeDBUser.MatchString(user) {
			return SystemActionResult{}, errors.New("enter a valid user name")
		}
		sql := `db.getSiblingDB("admin").changeUserPassword(` + jsString(user) + `,` + jsString(password) + `)`
		return s.runSystemAction(ctx, serverID, `mongosh --quiet --eval `+quote(sql), "Password updated for "+user)
	default:
		return SystemActionResult{}, fmt.Errorf("changing passwords is not supported for %s", engineLabel(engine))
	}
}

func (s *Service) RenameDatabaseUser(ctx context.Context, serverID, engine, user, newName string) (SystemActionResult, error) {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if !safeDBUser.MatchString(user) || !safeDBUser.MatchString(newName) {
		return SystemActionResult{}, errors.New("enter valid user names")
	}
	switch engine {
	case "postgresql":
		return s.runSystemAction(ctx, serverID, pgExecScript("ALTER ROLE "+pgIdent(user)+" RENAME TO "+pgIdent(newName)+";"), "User renamed to "+newName)
	case "mysql":
		u, host := splitMySQLUser(user)
		return s.runSystemAction(ctx, serverID, myExecScript("RENAME USER "+sqlLiteral(u)+"@"+sqlLiteral(host)+" TO "+sqlLiteral(newName)+"@"+sqlLiteral(host)+";"), "User renamed to "+newName)
	default:
		return SystemActionResult{}, fmt.Errorf("renaming users is not supported for %s", engineLabel(engine))
	}
}

func (s *Service) GrantDatabaseUser(ctx context.Context, serverID string, in GrantDatabaseInput) (SystemActionResult, error) {
	engine := strings.ToLower(strings.TrimSpace(in.Engine))
	database := strings.TrimSpace(in.Database)
	user := strings.TrimSpace(in.User)
	privileges := strings.ToUpper(strings.TrimSpace(in.Privileges))
	if privileges == "" {
		privileges = "ALL PRIVILEGES"
	}
	if privileges != "ALL PRIVILEGES" && privileges != "ALL" && privileges != "SELECT" && privileges != "INSERT, UPDATE, DELETE" && privileges != "SELECT, INSERT, UPDATE, DELETE" {
		return SystemActionResult{}, errors.New("unsupported privileges")
	}
	if privileges == "ALL" {
		privileges = "ALL PRIVILEGES"
	}
	if !safeDBName.MatchString(database) || !safeDBUser.MatchString(strings.SplitN(user, "@", 2)[0]) {
		return SystemActionResult{}, errors.New("enter a valid database and user")
	}
	switch engine {
	case "postgresql":
		databaseSQL := "GRANT " + privileges + " ON DATABASE " + pgIdent(database) + " TO " + pgIdent(user) + ";"
		schemaSQL := "GRANT USAGE ON SCHEMA public TO " + pgIdent(user) + ";" +
			" GRANT " + privileges + " ON ALL TABLES IN SCHEMA public TO " + pgIdent(user) + ";"
		if privileges == "ALL PRIVILEGES" {
			schemaSQL += " GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO " + pgIdent(user) + ";" +
				" ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL PRIVILEGES ON TABLES TO " + pgIdent(user) + ";" +
				" ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL PRIVILEGES ON SEQUENCES TO " + pgIdent(user) + ";"
		}
		script := pgExecScript(databaseSQL) + " && " + pgExecScriptIn(schemaSQL, database)
		return s.runSystemAction(ctx, serverID, script, "Granted "+privileges+" on "+database+" to "+user)
	case "mysql":
		u, host := splitMySQLUser(user)
		if !safeDBUser.MatchString(u) || !safeDBHost.MatchString(host) {
			return SystemActionResult{}, errors.New("enter a valid database and user")
		}
		sql := "GRANT " + privileges + " ON " + myIdent(database) + ".* TO " + sqlLiteral(u) + "@" + sqlLiteral(host) + ";"
		return s.runSystemAction(ctx, serverID, myExecScript(sql), "Granted "+privileges+" on "+database+" to "+user)
	case "mongodb":
		role := "readWrite"
		if privileges == "SELECT" {
			role = "read"
		}
		sql := `db.getSiblingDB(` + jsString(database) + `).grantRolesToUser(` + jsString(user) + `,[{role:` + jsString(role) + `,db:` + jsString(database) + `}])`
		return s.runSystemAction(ctx, serverID, `mongosh --quiet --eval `+quote(sql), "Granted access on "+database+" to "+user)
	default:
		return SystemActionResult{}, fmt.Errorf("grants are not supported for %s", engineLabel(engine))
	}
}

func (s *Service) CreateDatabaseAndUser(ctx context.Context, serverID string, in CreateDatabaseAndUserInput) (SystemActionResult, error) {
	engine := strings.ToLower(strings.TrimSpace(in.Engine))
	in.Database = strings.TrimSpace(in.Database)
	in.User = strings.TrimSpace(in.User)
	if !safeDBName.MatchString(in.Database) || !safeDBUser.MatchString(in.User) {
		return SystemActionResult{}, errors.New("enter a valid database and user name")
	}
	if err := validatePassword(in.Password); err != nil {
		return SystemActionResult{}, err
	}
	switch engine {
	case "postgresql":
		owner := strings.TrimSpace(in.Owner)
		if owner == "" {
			owner = in.User
		}
		if !safeDBUser.MatchString(owner) {
			return SystemActionResult{}, errors.New("enter a valid owner")
		}
		encoding := strings.TrimSpace(in.Encoding)
		if encoding == "" {
			encoding = "UTF8"
		}
		if !safeEnc.MatchString(encoding) {
			return SystemActionResult{}, errors.New("enter a valid encoding")
		}
		sql := "CREATE ROLE " + pgIdent(in.User) + " LOGIN PASSWORD " + sqlLiteral(in.Password) + ";" +
			" CREATE DATABASE " + pgIdent(in.Database) + " OWNER " + pgIdent(owner) + " ENCODING " + sqlLiteral(encoding) + ";" +
			" GRANT ALL PRIVILEGES ON DATABASE " + pgIdent(in.Database) + " TO " + pgIdent(in.User) + ";"
		return s.runSystemAction(ctx, serverID, pgExecScript(sql), "Database "+in.Database+" and user "+in.User+" created")
	case "mysql":
		encoding := strings.TrimSpace(in.Encoding)
		if encoding == "" {
			encoding = "utf8mb4"
		}
		if !safeEnc.MatchString(encoding) {
			return SystemActionResult{}, errors.New("enter a valid character set")
		}
		sql := "CREATE DATABASE " + myIdent(in.Database) + " CHARACTER SET " + encoding + ";" +
			" CREATE USER " + sqlLiteral(in.User) + "@'%' IDENTIFIED BY " + sqlLiteral(in.Password) + ";" +
			" GRANT ALL PRIVILEGES ON " + myIdent(in.Database) + ".* TO " + sqlLiteral(in.User) + "@'%';"
		return s.runSystemAction(ctx, serverID, myExecScript(sql), "Database "+in.Database+" and user "+in.User+" created")
	default:
		return SystemActionResult{}, fmt.Errorf("combined creation is not supported for %s", engineLabel(engine))
	}
}

func jsString(value string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `"`, `\"`) + `"`
}
