package remote

import (
	"fmt"
	"strings"
)

// DockerApp is a ready-made Compose app shown in the Docker Apps catalog.
// The compose function is intentionally unexported so it never reaches the
// frontend; only metadata is serialised.
type DockerApp struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	Port        int    `json:"port"`

	compose func(port int, secret string) string
}

type appEnv struct {
	key   string
	value string
}

type appVolume struct {
	name string
	path string
}

func env(key, value string) appEnv           { return appEnv{key: key, value: value} }
func vol(name, path string) appVolume        { return appVolume{name: name, path: path} }
func envList(items ...appEnv) []appEnv       { return items }
func volList(items ...appVolume) []appVolume { return items }

func resolveEnv(items []appEnv, port int, secret string) string {
	var b strings.Builder
	for _, item := range items {
		value := strings.ReplaceAll(item.value, "{secret}", secret)
		value = strings.ReplaceAll(value, "{port}", fmt.Sprint(port))
		fmt.Fprintf(&b, "      - %s=%s\n", item.key, value)
	}
	return b.String()
}

func resolveVolumes(items []appVolume) string {
	var b strings.Builder
	b.WriteString("    volumes:\n")
	for _, item := range items {
		fmt.Fprintf(&b, "      - %s:%s\n", item.name, item.path)
	}
	return b.String()
}

func volumeDecls(items []appVolume) string {
	var b strings.Builder
	b.WriteString("volumes:\n")
	for _, item := range items {
		fmt.Fprintf(&b, "  %s:\n", item.name)
	}
	return b.String()
}

func singleServiceCompose(
	image string,
	containerPort int,
	envs []appEnv,
	volumes []appVolume,
	extra string,
) func(port int, secret string) string {
	return func(port int, secret string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "services:\n  app:\n    image: %s\n    restart: unless-stopped\n", image)
		fmt.Fprintf(&b, "    ports:\n      - \"127.0.0.1:%d:%d\"\n", port, containerPort)
		if len(envs) > 0 {
			b.WriteString("    environment:\n")
			b.WriteString(resolveEnv(envs, port, secret))
		}
		if len(volumes) > 0 {
			b.WriteString(resolveVolumes(volumes))
		}
		if extra != "" {
			b.WriteString(extra)
		}
		if len(volumes) > 0 {
			b.WriteString(volumeDecls(volumes))
		}
		return b.String()
	}
}

func postgresService(dbName, dbUser, secret string) string {
	return fmt.Sprintf(`  db:
    image: postgres:16-alpine
    restart: unless-stopped
    environment:
      - POSTGRES_DB=%s
      - POSTGRES_USER=%s
      - POSTGRES_PASSWORD=%s
    volumes:
      - db_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U %s -d %s"]
      interval: 5s
      timeout: 5s
      retries: 20
`, dbName, dbUser, secret, dbUser, dbName)
}

func redisService() string {
	return `  redis:
    image: redis:7-alpine
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 20
`
}

var dockerAppCatalog = []DockerApp{
	{
		ID: "n8n", Name: "n8n", Category: "Automation",
		Description: "Automate work across your apps with visual workflows, webhooks and AI steps.",
		Icon:        "bolt", Color: "#ea4b71", Port: 5678,
		compose: singleServiceCompose("docker.n8n.io/n8nio/n8n:latest", 5678,
			envList(
				env("N8N_HOST", "127.0.0.1"),
				env("N8N_PORT", "5678"),
				env("N8N_PROTOCOL", "http"),
				env("N8N_SECURE_COOKIE", "false"),
				env("GENERIC_TIMEZONE", "UTC"),
			),
			volList(vol("app_data", "/home/node/.n8n")), "",
		),
	},
	{
		ID: "uptime-kuma", Name: "Uptime Kuma", Category: "Monitoring",
		Description: "Watch your websites, APIs and servers, and get an alert the moment one goes down.",
		Icon:        "activity", Color: "#3bd671", Port: 3001,
		compose: singleServiceCompose("louislam/uptime-kuma:1", 3001, nil,
			volList(vol("app_data", "/app/data")), "",
		),
	},
	{
		ID: "vaultwarden", Name: "Vaultwarden", Category: "Security",
		Description: "A password manager for you and your team that works with the Bitwarden apps and browser extensions.",
		Icon:        "lock", Color: "#175ddc", Port: 8080,
		compose: singleServiceCompose("vaultwarden/server:latest", 80,
			envList(
				env("ADMIN_TOKEN", "{secret}"),
				env("SIGNUPS_ALLOWED", "true"),
			),
			volList(vol("app_data", "/data")), "",
		),
	},
	{
		ID: "nextcloud", Name: "Nextcloud", Category: "Files & office",
		Description: "Files, calendars, contacts and sharing for your team, like Google Drive on your own server.",
		Icon:        "folder", Color: "#0082c9", Port: 8081,
		compose: singleServiceCompose("nextcloud:apache", 80,
			envList(
				env("NEXTCLOUD_ADMIN_USER", "admin"),
				env("NEXTCLOUD_ADMIN_PASSWORD", "{secret}"),
				env("NEXTCLOUD_TRUSTED_DOMAINS", "localhost"),
			),
			volList(vol("app_data", "/var/www/html")), "",
		),
	},
	{
		ID: "odoo", Name: "Odoo", Category: "Business",
		Description: "Run the business in one place: CRM, sales, invoicing, inventory, projects and more, as apps you switch on.",
		Icon:        "package", Color: "#714b67", Port: 8069,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
%s  app:
    image: odoo:17
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:8069"
    environment:
      - HOST=db
      - USER=odoo
      - PASSWORD=%s
    volumes:
      - app_data:/var/lib/odoo
volumes:
  db_data:
  app_data:
`, postgresService("postgres", "odoo", secret), port, secret)
		},
	},
	{
		ID: "twenty", Name: "Twenty", Category: "Business",
		Description: "A modern CRM for your customers, deals and pipeline, shaped around how your team sells.",
		Icon:        "users", Color: "#2c2c2c", Port: 3000,
		compose: func(port int, secret string) string {
			serverEnv := fmt.Sprintf(`      - PG_DATABASE_URL=postgresql://postgres:%s@db:5432/default
      - REDIS_URL=redis://redis:6379
      - SERVER_URL=http://localhost:%d
      - APP_SECRET=%s
`, secret, port, secret)
			return fmt.Sprintf(`services:
%s%s  server:
    image: twentycrm/twenty:latest
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:3000"
    environment:
%s    volumes:
      - server_data:/app/packages/twenty-server/.local-storage
  worker:
    image: twentycrm/twenty:latest
    restart: unless-stopped
    depends_on:
      - server
    environment:
%s    command: ["yarn", "worker:prod"]
volumes:
  db_data:
  server_data:
`, postgresService("default", "postgres", secret), redisService(), port, serverEnv, serverEnv)
		},
	},
	{
		ID: "open-webui", Name: "Open WebUI", Category: "AI",
		Description: "A private ChatGPT-style workspace for your team, on the AI models and API keys you choose.",
		Icon:        "notes", Color: "#1f2937", Port: 3002,
		compose: singleServiceCompose("ghcr.io/open-webui/open-webui:main", 8080, nil,
			volList(vol("app_data", "/app/backend/data")), "",
		),
	},
	{
		ID: "flowise", Name: "Flowise", Category: "AI",
		Description: "Build AI agents and chatbots on your own documents with drag and drop, then add them to your site or apps.",
		Icon:        "code", Color: "#4b3f72", Port: 3003,
		compose: singleServiceCompose("flowiseai/flowise:latest", 3000,
			envList(
				env("PORT", "3000"),
				env("FLOWISE_USERNAME", "admin"),
				env("FLOWISE_PASSWORD", "{secret}"),
			),
			volList(vol("app_data", "/root/.flowise")), "",
		),
	},
	{
		ID: "mattermost", Name: "Mattermost", Category: "Teamwork",
		Description: "Team chat with channels, threads, calls and file sharing, like Slack, with your messages on your server.",
		Icon:        "list", Color: "#1e325c", Port: 8065,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
%s  app:
    image: mattermost/mattermost-team-edition:latest
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:8065"
    environment:
      - MM_SQLSETTINGS_DRIVERNAME=postgres
      - MM_SQLSETTINGS_DATASOURCE=postgres://mmuser:%s@db:5432/mattermost?sslmode=disable&connect_timeout=10
      - MM_SERVICESETTINGS_SITEURL=http://localhost:%d
      - MM_FILESETTINGS_MAXFILESIZE=52428800
    volumes:
      - app_data:/mattermost/data
      - app_config:/mattermost/config
      - app_logs:/mattermost/logs
      - app_plugins:/mattermost/plugins
      - app_client_plugins:/mattermost/client/plugins
volumes:
  db_data:
  app_data:
  app_config:
  app_logs:
  app_plugins:
  app_client_plugins:
`, postgresService("mattermost", "mmuser", secret), port, secret, port)
		},
	},
	{
		ID: "nocodb", Name: "NocoDB", Category: "Business",
		Description: "Spreadsheet-style databases for your team, like Airtable, with forms, views and an API.",
		Icon:        "table", Color: "#2f6fed", Port: 8082,
		compose: singleServiceCompose("nocodb/nocodb:latest", 8080,
			envList(env("NC_AUTH_JWT_SECRET", "{secret}")),
			volList(vol("app_data", "/usr/app/data")), "",
		),
	},
	{
		ID: "paperless-ngx", Name: "Paperless-ngx", Category: "Files & office",
		Description: "Scan, file and search every invoice, contract and letter, with text recognition and automatic tags.",
		Icon:        "file", Color: "#2e7d32", Port: 8000,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
%s  app:
    image: ghcr.io/paperless-ngx/paperless-ngx:latest
    restart: unless-stopped
    depends_on:
      redis:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:8000"
    environment:
      - PAPERLESS_REDIS=redis://redis:6379
      - PAPERLESS_SECRET_KEY=%s
      - PAPERLESS_URL=http://localhost:%d
      - PAPERLESS_ADMIN_USER=admin
      - PAPERLESS_ADMIN_PASSWORD=%s
      - PAPERLESS_OCR_LANGUAGE=eng
    volumes:
      - app_data:/usr/src/paperless/data
      - app_media:/usr/src/paperless/media
      - app_consume:/usr/src/paperless/consume
volumes:
  app_data:
  app_media:
  app_consume:
`, redisService(), port, secret, port, secret)
		},
	},
	{
		ID: "docuseal", Name: "DocuSeal", Category: "Business",
		Description: "Send contracts and forms to sign online, like DocuSign, and keep the signed copies on your server.",
		Icon:        "edit", Color: "#5b21b6", Port: 3004,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
%s  app:
    image: docuseal/docuseal:latest
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:3000"
    environment:
      - DATABASE_URL=postgresql://docuseal:%s@db:5432/docuseal
      - SECRET_KEY_BASE=%s
    volumes:
      - app_data:/data
volumes:
  db_data:
  app_data:
`, postgresService("docuseal", "docuseal", secret), port, secret, secret)
		},
	},
	{
		ID: "stirling-pdf", Name: "Stirling PDF", Category: "Files & office",
		Description: "Merge, split, sign, compress, convert and edit PDFs in the browser, without sending them to anyone.",
		Icon:        "file", Color: "#d94141", Port: 8083,
		compose: singleServiceCompose("frooodle/s-pdf:latest", 8080, nil,
			volList(vol("app_data", "/configs")), "",
		),
	},
	{
		ID: "gitea", Name: "Gitea", Category: "Developer tools",
		Description: "Host your Git repositories with issues, pull requests, packages and CI, like a private GitHub.",
		Icon:        "code", Color: "#609926", Port: 3005,
		compose: singleServiceCompose("gitea/gitea:1.22", 3000,
			envList(
				env("GITEA__server__ROOT_URL", "http://localhost:{port}/"),
				env("GITEA__server__HTTP_PORT", "3000"),
				env("GITEA__database__DB_TYPE", "sqlite3"),
				env("GITEA__security__INSTALL_LOCK", "true"),
				env("GITEA__service__DISABLE_REGISTRATION", "false"),
			),
			volList(
				vol("app_data", "/data"),
				vol("app_config", "/etc/gitea"),
			), "",
		),
	},
	{
		ID: "ghost", Name: "Ghost", Category: "Websites",
		Description: "Publish a blog or newsletter and grow paid memberships, on your own server.",
		Icon:        "globe", Color: "#15171a", Port: 2368,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
  app:
    image: ghost:5
    restart: unless-stopped
    ports:
      - "127.0.0.1:%d:2368"
    environment:
      - url=http://localhost:%d
      - database__client=sqlite3
      - database__connection__filename=/var/lib/ghost/content/data/ghost.db
    volumes:
      - app_data:/var/lib/ghost/content
volumes:
  app_data:
`, port, port)
		},
	},
	{
		ID: "umami", Name: "Umami", Category: "Analytics",
		Description: "Simple, privacy-friendly website analytics without cookies or a consent banner.",
		Icon:        "chart", Color: "#2563eb", Port: 3006,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
%s  app:
    image: ghcr.io/umami-software/umami:postgresql-latest
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:3000"
    environment:
      - DATABASE_URL=postgresql://umami:%s@db:5432/umami
      - DATABASE_TYPE=postgresql
      - APP_SECRET=%s
volumes:
  db_data:
`, postgresService("umami", "umami", secret), port, secret, secret)
		},
	},
	{
		ID: "metabase", Name: "Metabase", Category: "Analytics",
		Description: "Dashboards and charts on your own databases, so the whole team can answer questions without SQL.",
		Icon:        "chart", Color: "#509ee3", Port: 3007,
		compose: singleServiceCompose("metabase/metabase:latest", 3000,
			envList(env("MB_DB_FILE", "/metabase-data/metabase.db")),
			volList(vol("app_data", "/metabase-data")), "",
		),
	},
	{
		ID: "grafana", Name: "Grafana", Category: "Monitoring",
		Description: "Dashboards and alerts for your metrics, logs and databases.",
		Icon:        "activity", Color: "#f46800", Port: 3008,
		compose: singleServiceCompose("grafana/grafana:latest", 3000,
			envList(
				env("GF_SECURITY_ADMIN_USER", "admin"),
				env("GF_SECURITY_ADMIN_PASSWORD", "{secret}"),
				env("GF_SERVER_ROOT_URL", "http://localhost:{port}"),
			),
			volList(vol("app_data", "/var/lib/grafana")), "",
		),
	},
	{
		ID: "listmonk", Name: "listmonk", Category: "Marketing",
		Description: "Send newsletters and manage mailing lists of any size, with your own email provider.",
		Icon:        "receipt", Color: "#e88c30", Port: 9000,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
%s  app:
    image: listmonk/listmonk:latest
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:9000"
    command: ["sh", "-c", "./listmonk --install --idempotent --yes --config '' && ./listmonk --config ''"]
    environment:
      - LISTMONK_app__address=0.0.0.0:9000
      - LISTMONK_db__host=db
      - LISTMONK_db__port=5432
      - LISTMONK_db__user=listmonk
      - LISTMONK_db__password=%s
      - LISTMONK_db__database=listmonk
      - LISTMONK_db__ssl_mode=disable
      - LISTMONK_ADMIN_USER=admin
      - LISTMONK_ADMIN_PASSWORD=%s
volumes:
  db_data:
`, postgresService("listmonk", "listmonk", secret), port, secret, secret)
		},
	},
	{
		ID: "kimai", Name: "Kimai", Category: "Business",
		Description: "Track the time your team spends on clients and projects, and turn it into timesheets and invoices.",
		Icon:        "clock", Color: "#3b82f6", Port: 8001,
		compose: func(port int, secret string) string {
			return fmt.Sprintf(`services:
  db:
    image: mariadb:10.11
    restart: unless-stopped
    environment:
      - MARIADB_DATABASE=kimai
      - MARIADB_USER=kimai
      - MARIADB_PASSWORD=%s
      - MARIADB_ROOT_PASSWORD=%s
    volumes:
      - db_data:/var/lib/mysql
    healthcheck:
      test: ["CMD-SHELL", "mariadb-admin ping -h 127.0.0.1 -u root -p%s"]
      interval: 5s
      timeout: 5s
      retries: 20
  app:
    image: kimai/kimai2:apache
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports:
      - "127.0.0.1:%d:8001"
    environment:
      - APP_ENV=prod
      - DATABASE_URL=mysql://kimai:%s@db:3306/kimai?serverVersion=10.11.2-MariaDB&charset=utf8mb4
      - TRUSTED_HOSTS=localhost
      - ADMINUSER=admin
      - ADMINPASS=%s
    volumes:
      - app_data:/opt/kimai/var
volumes:
  db_data:
  app_data:
`, secret, secret, secret, port, secret, secret)
		},
	},
	{
		ID: "postgresql", Name: "PostgreSQL", Category: "Databases",
		Description: "A reliable relational database for your apps, with the pgAdmin-compatible tools you already know.",
		Icon:        "database", Color: "#336791", Port: 5432,
		compose: singleServiceCompose("postgres:16-alpine", 5432,
			envList(
				env("POSTGRES_DB", "daystack"),
				env("POSTGRES_USER", "daystack"),
				env("POSTGRES_PASSWORD", "{secret}"),
			),
			volList(vol("app_data", "/var/lib/postgresql/data")), "",
		),
	},
	{
		ID: "mysql", Name: "MySQL", Category: "Databases",
		Description: "The most popular open-source database, ready for your web and business apps.",
		Icon:        "database", Color: "#00758f", Port: 3306,
		compose: singleServiceCompose("mysql:8.4", 3306,
			envList(
				env("MYSQL_ROOT_PASSWORD", "{secret}"),
				env("MYSQL_DATABASE", "daystack"),
				env("MYSQL_USER", "daystack"),
				env("MYSQL_PASSWORD", "{secret}"),
			),
			volList(vol("app_data", "/var/lib/mysql")), "",
		),
	},
	{
		ID: "redis", Name: "Redis", Category: "Databases",
		Description: "A fast in-memory store for caches, queues and sessions.",
		Icon:        "layers", Color: "#dc382d", Port: 6379,
		compose: singleServiceCompose("redis:7-alpine", 6379, nil,
			volList(vol("app_data", "/data")),
			"    command: [\"redis-server\", \"--appendonly\", \"yes\"]\n",
		),
	},
	{
		ID: "mongodb", Name: "MongoDB", Category: "Databases",
		Description: "A document database for modern apps, with flexible JSON-style records.",
		Icon:        "database", Color: "#47a248", Port: 27017,
		compose: singleServiceCompose("mongo:7", 27017,
			envList(
				env("MONGO_INITDB_ROOT_USERNAME", "daystack"),
				env("MONGO_INITDB_ROOT_PASSWORD", "{secret}"),
			),
			volList(vol("app_data", "/data/db")), "",
		),
	},
}

// DockerApps returns the static catalog metadata. The compose recipes are not
// serialised because the frontend never needs them.
func DockerApps() []DockerApp {
	out := make([]DockerApp, len(dockerAppCatalog))
	copy(out, dockerAppCatalog)
	return out
}

func findDockerApp(id string) (DockerApp, bool) {
	for _, app := range dockerAppCatalog {
		if app.ID == id {
			return app, true
		}
	}
	return DockerApp{}, false
}

func buildDockerAppCompose(app DockerApp, port int, secret string) string {
	if app.compose == nil {
		return ""
	}
	return app.compose(port, secret)
}
