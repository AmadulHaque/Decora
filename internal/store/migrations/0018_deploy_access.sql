-- 0018_deploy_access.sql — Deploy access choices (port/domain) per project.
CREATE TABLE IF NOT EXISTS deploy_access (
    project_id    TEXT PRIMARY KEY,
    server_id     TEXT NOT NULL,
    mode          TEXT NOT NULL DEFAULT 'auto',
    port          INTEGER NOT NULL DEFAULT 0,
    domain        TEXT NOT NULL DEFAULT '',
    url           TEXT NOT NULL DEFAULT '',
    firewall_note TEXT NOT NULL DEFAULT '',
    updated_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_deploy_access_server ON deploy_access(server_id, port);
