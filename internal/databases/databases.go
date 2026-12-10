package databases

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Database struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	DatabaseName string `json:"databaseName"`
	FilePath     string `json:"filePath,omitempty"`
	ServerID     string `json:"serverId,omitempty"`
	SortOrder    int    `json:"sortOrder"`
	HasSecret    bool   `json:"hasSecret"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type Input struct {
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	Host         string `json:"host,omitempty"`
	Port         int    `json:"port,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	DatabaseName string `json:"databaseName,omitempty"`
	FilePath     string `json:"filePath,omitempty"`
	ServerID     string `json:"serverId,omitempty"`
}

// Credentials is internal connection material, never returned to the UI.
type Credentials struct {
	ID           string
	Name         string
	Engine       string
	Host         string
	Port         int
	Username     string
	Password     string
	DatabaseName string
	FilePath     string
	ServerID     string
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

const columns = `id, name, engine, host, port, username, COALESCE(database_name,''),
	COALESCE(file_path,''), COALESCE(server_id,''), sort_order, COALESCE(password,'') <> '',
	created_at, updated_at`

func scan(row interface{ Scan(...any) error }) (Database, error) {
	var d Database
	var hasSecret int
	err := row.Scan(&d.ID, &d.Name, &d.Engine, &d.Host, &d.Port, &d.Username,
		&d.DatabaseName, &d.FilePath, &d.ServerID, &d.SortOrder, &hasSecret,
		&d.CreatedAt, &d.UpdatedAt)
	d.HasSecret = hasSecret == 1
	return d, err
}

func (s *Service) List(ctx context.Context) ([]Database, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM databases ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Database{}
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Database, error) {
	d, err := scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM databases WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Database{}, apperr.New("database_not_found", "database not found")
	}
	return d, err
}

func (s *Service) Create(ctx context.Context, in Input) (Database, error) {
	in = normalise(in)
	if err := validate(in); err != nil {
		return Database{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO databases
		(id, name, engine, host, port, username, password, database_name, file_path,
		 server_id, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order),0)+1 FROM databases), ?, ?)`,
		id, strings.TrimSpace(in.Name), in.Engine, strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), nullIfEmpty(in.Password), strings.TrimSpace(in.DatabaseName),
		nullIfEmpty(in.FilePath), nullIfEmpty(in.ServerID), now, now)
	if err != nil {
		return Database{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Database, error) {
	in = normalise(in)
	if err := validate(in); err != nil {
		return Database{}, err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE databases SET
		name = ?, engine = ?, host = ?, port = ?, username = ?, database_name = ?,
		file_path = ?, server_id = ?, password = COALESCE(?, password), updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), in.Engine, strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), strings.TrimSpace(in.DatabaseName), nullIfEmpty(in.FilePath),
		nullIfEmpty(in.ServerID), nullIfEmpty(in.Password),
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Database{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM databases WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("database_not_found", "database not found")
	}
	return nil
}

func (s *Service) Credentials(ctx context.Context, id string) (Credentials, error) {
	var c Credentials
	err := s.db.QueryRowContext(ctx, `SELECT id, name, engine, host, port, username,
		COALESCE(password,''), COALESCE(database_name,''), COALESCE(file_path,''), COALESCE(server_id,'')
		FROM databases WHERE id = ?`, id).Scan(&c.ID, &c.Name, &c.Engine, &c.Host,
		&c.Port, &c.Username, &c.Password, &c.DatabaseName, &c.FilePath, &c.ServerID)
	if err == sql.ErrNoRows {
		return c, apperr.New("database_not_found", "database not found")
	}
	return c, err
}

func normalise(in Input) Input {
	if in.Engine == "sqlite" {
		in.Host, in.Port, in.Username = "", 0, ""
		return in
	}
	if in.Port == 0 {
		if in.Engine == "mysql" {
			in.Port = 3306
		} else {
			in.Port = 5432
		}
	}
	return in
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("database_name_required", "connection name is required")
	}
	switch in.Engine {
	case "sqlite":
		if strings.TrimSpace(in.FilePath) == "" {
			return apperr.New("database_file_required", "database file path is required")
		}
	case "postgresql", "mysql":
		if strings.TrimSpace(in.Host) == "" {
			return apperr.New("database_host_required", "host is required")
		}
		if strings.TrimSpace(in.Username) == "" {
			return apperr.New("database_user_required", "username is required")
		}
		if strings.TrimSpace(in.DatabaseName) == "" {
			return apperr.New("database_db_required", "database name is required")
		}
	default:
		return apperr.New("database_engine_invalid", "engine must be postgresql, mysql or sqlite")
	}
	return nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
