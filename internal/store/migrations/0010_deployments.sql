-- 0010_deployments.sql — Deploy history and managed releases.

CREATE TABLE deployments (
    id               TEXT PRIMARY KEY,
    server_id        TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    source           TEXT NOT NULL,
    stack            TEXT NOT NULL,
    mode             TEXT NOT NULL,
    target_path      TEXT NOT NULL,
    root_folder      TEXT NOT NULL,
    repository       TEXT NOT NULL DEFAULT '',
    branch           TEXT NOT NULL DEFAULT '',
    before_script    TEXT NOT NULL DEFAULT '',
    after_script     TEXT NOT NULL DEFAULT '',
    health_check_url TEXT NOT NULL DEFAULT '',
    keep_releases    INTEGER NOT NULL DEFAULT 5,
    environment      TEXT NOT NULL DEFAULT 'production',
    status           TEXT NOT NULL,
    message          TEXT NOT NULL DEFAULT '',
    release          TEXT NOT NULL DEFAULT '',
    output           TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX deployments_server_created ON deployments(server_id, created_at DESC);

CREATE TABLE deploy_releases (
    id          TEXT PRIMARY KEY,
    server_id   TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    target_path TEXT NOT NULL,
    root_folder TEXT NOT NULL,
    release     TEXT NOT NULL,
    active      INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    UNIQUE(server_id, target_path, root_folder, release)
);
