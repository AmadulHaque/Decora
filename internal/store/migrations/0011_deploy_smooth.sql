-- 0011_deploy_smooth.sql — Deploy projects, async job progress and service config.

CREATE TABLE IF NOT EXISTS deploy_projects (
    id               TEXT PRIMARY KEY,
    server_id        TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    source           TEXT NOT NULL,
    stack            TEXT NOT NULL,
    repository       TEXT NOT NULL DEFAULT '',
    branch           TEXT NOT NULL DEFAULT 'main',
    zip_path         TEXT NOT NULL DEFAULT '',
    zip_name         TEXT NOT NULL DEFAULT '',
    zip_size         INTEGER NOT NULL DEFAULT 0,
    is_private       INTEGER NOT NULL DEFAULT 0,
    mode             TEXT NOT NULL DEFAULT 'managed',
    target_path      TEXT NOT NULL,
    root_folder      TEXT NOT NULL,
    before_script    TEXT NOT NULL DEFAULT '',
    after_script     TEXT NOT NULL DEFAULT '',
    health_check_url TEXT NOT NULL DEFAULT '',
    keep_releases    INTEGER NOT NULL DEFAULT 5,
    environment      TEXT NOT NULL DEFAULT 'production',
    timeout_secs     INTEGER NOT NULL DEFAULT 300,
    services_json    TEXT NOT NULL DEFAULT '[]',
    template         TEXT NOT NULL DEFAULT 'manual',
    auto_deploy      INTEGER NOT NULL DEFAULT 0,
    notify_failure   INTEGER NOT NULL DEFAULT 1,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS deploy_projects_server ON deploy_projects(server_id, updated_at DESC);

ALTER TABLE deployments ADD COLUMN project_id TEXT NOT NULL DEFAULT '';
ALTER TABLE deployments ADD COLUMN steps_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE deployments ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE deployments ADD COLUMN source_detail TEXT NOT NULL DEFAULT '';
ALTER TABLE deployments ADD COLUMN trigger_kind TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE deployments ADD COLUMN site_url TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS deployments_project_created ON deployments(project_id, created_at DESC);
