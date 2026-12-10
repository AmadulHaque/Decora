// Package dbstudio connects to the saved MySQL, MariaDB, PostgreSQL and SQLite
// databases, inspects their structure and runs user queries.
package dbstudio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/ssh"
	_ "modernc.org/sqlite"

	"daystack/internal/databases"
	"daystack/internal/remote"
)

type TableInfo struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Rows   int64  `json:"rows"`
}

type Info struct {
	Engine    string      `json:"engine"`
	Database  string      `json:"database"`
	Schema    string      `json:"schema"`
	Databases []string    `json:"databases"`
	Schemas   []string    `json:"schemas"`
	Tables    []TableInfo `json:"tables"`
}

type QueryResult struct {
	Columns      []string `json:"columns"`
	Rows         [][]any  `json:"rows"`
	RowsAffected int64    `json:"rowsAffected"`
	Message      string   `json:"message"`
	DurationMs   int64    `json:"durationMs"`
}

type ColumnInput struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Service struct {
	databases *databases.Service
	remote    *remote.Service
}

func New(db *databases.Service, remoteSvc *remote.Service) *Service {
	return &Service{databases: db, remote: remoteSvc}
}

type handle struct {
	db       *sql.DB
	engine   string
	database string
	cleanup  func()
}

func (s *Service) open(ctx context.Context, id, databaseOverride string) (*handle, error) {
	creds, err := s.databases.Credentials(ctx, id)
	if err != nil {
		return nil, err
	}
	engine := creds.Engine

	if engine == "sqlite" {
		dbPath, err := expandHome(creds.FilePath)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(dbPath); err != nil {
			return nil, fmt.Errorf("sqlite file not found: %s", dbPath)
		}
		db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)")
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		if err := ping(ctx, db); err != nil {
			db.Close()
			return nil, err
		}
		return &handle{db: db, engine: engine, database: "main", cleanup: func() { db.Close() }}, nil
	}

	database := creds.DatabaseName
	if databaseOverride != "" {
		database = databaseOverride
	}
	addr := net.JoinHostPort(creds.Host, strconv.Itoa(creds.Port))
	cleanup := func() {}

	if creds.ServerID != "" {
		client, err := s.remote.Dial(ctx, creds.ServerID)
		if err != nil {
			return nil, err
		}
		proxyAddr, closeProxy, err := sshProxy(client, addr)
		if err != nil {
			client.Close()
			return nil, err
		}
		addr = proxyAddr
		cleanup = closeProxy
	}

	var db *sql.DB
	switch engine {
	case "postgresql":
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(creds.Username, creds.Password),
			Host:   addr,
			Path:   "/" + database,
		}
		q := u.Query()
		q.Set("sslmode", "prefer")
		q.Set("connect_timeout", "10")
		u.RawQuery = q.Encode()
		db, err = sql.Open("pgx", u.String())
	case "mysql":
		cfg := mysql.NewConfig()
		cfg.User = creds.Username
		cfg.Passwd = creds.Password
		cfg.Net = "tcp"
		cfg.Addr = addr
		cfg.DBName = database
		cfg.ParseTime = true
		cfg.Timeout = 10 * time.Second
		cfg.ReadTimeout = 45 * time.Second
		cfg.WriteTimeout = 45 * time.Second
		db, err = sql.Open("mysql", cfg.FormatDSN())
	default:
		cleanup()
		return nil, fmt.Errorf("unsupported database engine %q", engine)
	}
	if err != nil {
		cleanup()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := ping(ctx, db); err != nil {
		db.Close()
		cleanup()
		return nil, err
	}
	return &handle{
		db:       db,
		engine:   engine,
		database: database,
		cleanup: func() {
			db.Close()
			cleanup()
		},
	}, nil
}

func ping(ctx context.Context, db *sql.DB) error {
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}
	return nil
}

func sshProxy(client *ssh.Client, target string) (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	go func() {
		for {
			local, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer local.Close()
				remoteConn, err := client.Dial("tcp", target)
				if err != nil {
					return
				}
				defer remoteConn.Close()
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(remoteConn, local); done <- struct{}{} }()
				go func() { _, _ = io.Copy(local, remoteConn); done <- struct{}{} }()
				<-done
			}()
		}
	}()
	return listener.Addr().String(), func() {
		listener.Close()
		client.Close()
	}, nil
}

func expandHome(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("database path is empty")
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, strings.TrimPrefix(p, "~")), nil
	}
	return p, nil
}

func quoteIdent(engine, ident string) string {
	if engine == "mysql" {
		return "`" + strings.ReplaceAll(ident, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func qualify(engine, schema, table string) string {
	if schema == "" {
		return quoteIdent(engine, table)
	}
	return quoteIdent(engine, schema) + "." + quoteIdent(engine, table)
}

// splitQualified is only used for display helpers.
func splitQualified(name string) (string, string) {
	parts := strings.SplitN(name, ".", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", name
}

var _ = path.Join
