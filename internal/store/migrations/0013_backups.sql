-- 0013_backups.sql — backup jobs, runs, restores, retention and schedule slots.

CREATE TABLE backup_jobs (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    type             TEXT NOT NULL CHECK (type IN ('database','files')),
    server_id        TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_ref     TEXT,
    source_path      TEXT,
    exclude_patterns TEXT NOT NULL DEFAULT '[]',
    schedule_kind    TEXT NOT NULL DEFAULT 'manual' CHECK (schedule_kind IN ('manual','daily','weekly')),
    schedule_time    TEXT NOT NULL DEFAULT '02:00',
    schedule_weekday INTEGER NOT NULL DEFAULT 0,
    target_local_dir TEXT NOT NULL DEFAULT '',
    target_remote_dir TEXT NOT NULL DEFAULT '',
    keep_last_n      INTEGER NOT NULL DEFAULT 0,
    keep_days        INTEGER NOT NULL DEFAULT 0,
    compression      INTEGER NOT NULL DEFAULT 1,
    enabled          INTEGER NOT NULL DEFAULT 1,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
CREATE INDEX idx_backup_jobs_enabled ON backup_jobs(enabled, schedule_kind);

CREATE TABLE backup_runs (
    id                TEXT PRIMARY KEY,
    job_id            TEXT REFERENCES backup_jobs(id) ON DELETE CASCADE,
    server_id         TEXT REFERENCES servers(id) ON DELETE SET NULL,
    trigger_kind      TEXT NOT NULL DEFAULT 'manual' CHECK (trigger_kind IN ('manual','scheduled','missed-catchup','restore-safety')),
    status            TEXT NOT NULL CHECK (status IN ('running','success','failed','cancelled')),
    scheduled_for     TEXT,
    started_at        TEXT NOT NULL,
    finished_at       TEXT NOT NULL DEFAULT '',
    duration_ms       INTEGER NOT NULL DEFAULT 0,
    size_bytes        INTEGER NOT NULL DEFAULT 0,
    checksum_sha256   TEXT NOT NULL DEFAULT '',
    local_path        TEXT NOT NULL DEFAULT '',
    remote_path       TEXT NOT NULL DEFAULT '',
    error_message     TEXT NOT NULL DEFAULT '',
    error_detail      TEXT NOT NULL DEFAULT '',
    verified          INTEGER NOT NULL DEFAULT 0,
    created_by_app    INTEGER NOT NULL DEFAULT 1,
    pruned_at         TEXT NOT NULL DEFAULT '',
    prune_error       TEXT NOT NULL DEFAULT '',
    deleted_at        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_backup_runs_job ON backup_runs(job_id, started_at DESC);
CREATE INDEX idx_backup_runs_server ON backup_runs(server_id, started_at DESC);
CREATE INDEX idx_backup_runs_status ON backup_runs(status);
CREATE UNIQUE INDEX idx_backup_runs_slot ON backup_runs(job_id, scheduled_for);

CREATE TABLE backup_restores (
    id                    TEXT PRIMARY KEY,
    run_id                TEXT NOT NULL REFERENCES backup_runs(id) ON DELETE CASCADE,
    target_server_id      TEXT REFERENCES servers(id) ON DELETE SET NULL,
    target_database       TEXT NOT NULL DEFAULT '',
    target_engine         TEXT NOT NULL DEFAULT '',
    safety_backup_run_id  TEXT REFERENCES backup_runs(id) ON DELETE SET NULL,
    status                TEXT NOT NULL CHECK (status IN ('running','success','failed','cancelled')),
    started_at            TEXT NOT NULL,
    finished_at           TEXT NOT NULL DEFAULT '',
    error_message         TEXT NOT NULL DEFAULT '',
    error_detail          TEXT NOT NULL DEFAULT '',
    message               TEXT NOT NULL DEFAULT '',
    verified              INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_backup_restores_run ON backup_restores(run_id, started_at DESC);
