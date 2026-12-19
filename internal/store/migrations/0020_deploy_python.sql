-- 0020_deploy_python.sql — Managed Python app runtime for Deploy.
CREATE TABLE IF NOT EXISTS deploy_python_runtimes (
    project_id   TEXT PRIMARY KEY REFERENCES deploy_projects(id) ON DELETE CASCADE,
    server_id    TEXT NOT NULL,
    engine       TEXT NOT NULL DEFAULT 'uvicorn',
    framework    TEXT NOT NULL DEFAULT '',
    app          TEXT NOT NULL DEFAULT '',
    port         INTEGER NOT NULL DEFAULT 0,
    workers      INTEGER NOT NULL DEFAULT 0,
    access_port  INTEGER NOT NULL DEFAULT 0,
    service_name TEXT NOT NULL DEFAULT '',
    url          TEXT NOT NULL DEFAULT '',
    updated_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_deploy_python_runtimes_server ON deploy_python_runtimes(server_id, port);
