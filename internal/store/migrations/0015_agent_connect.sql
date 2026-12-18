-- 0015_agent_connect.sql — Agent Connect providers settings conversations safety audit.
-- Provider API keys live only in the OS keychain. No secret columns here.

CREATE TABLE agent_providers (
    id         TEXT PRIMARY KEY,
    base_url   TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);

CREATE TABLE agent_server_settings (
    server_id          TEXT PRIMARY KEY REFERENCES servers(id) ON DELETE CASCADE,
    provider           TEXT NOT NULL DEFAULT 'anthropic',
    model              TEXT NOT NULL DEFAULT '',
    effort             TEXT NOT NULL DEFAULT 'medium',
    max_tokens         INTEGER NOT NULL DEFAULT 200000,
    max_cost_usd       REAL NOT NULL DEFAULT 5,
    permissions        TEXT NOT NULL DEFAULT '{}',
    database_allowlist TEXT NOT NULL DEFAULT '[]',
    updated_at         TEXT NOT NULL
);

CREATE TABLE agent_conversations (
    id         TEXT PRIMARY KEY,
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_agent_conversations_server ON agent_conversations(server_id, updated_at DESC);

CREATE TABLE agent_messages (
    id              TEXT PRIMARY KEY,
    conversation_id TEXT NOT NULL REFERENCES agent_conversations(id) ON DELETE CASCADE,
    server_id       TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    role            TEXT NOT NULL,
    content         TEXT NOT NULL,
    tokens_in       INTEGER NOT NULL DEFAULT 0,
    tokens_out      INTEGER NOT NULL DEFAULT 0,
    cost_usd        REAL NOT NULL DEFAULT 0,
    model           TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL
);
CREATE INDEX idx_agent_messages_conversation ON agent_messages(conversation_id, created_at);

CREATE TABLE agent_actions (
    id              TEXT PRIMARY KEY,
    conversation_id TEXT REFERENCES agent_conversations(id) ON DELETE SET NULL,
    server_id       TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    tool            TEXT NOT NULL,
    module          TEXT NOT NULL,
    access          TEXT NOT NULL,
    title           TEXT NOT NULL,
    reason          TEXT NOT NULL DEFAULT '',
    arguments       TEXT NOT NULL DEFAULT '{}',
    preview         TEXT NOT NULL DEFAULT '',
    diff            TEXT NOT NULL DEFAULT '',
    risk            TEXT NOT NULL DEFAULT 'low',
    destructive     INTEGER NOT NULL DEFAULT 0,
    before_state    TEXT NOT NULL DEFAULT '',
    after_state     TEXT NOT NULL DEFAULT '',
    result          TEXT NOT NULL DEFAULT '',
    health_status   TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending',
    error           TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    decided_at      TEXT NOT NULL DEFAULT '',
    completed_at    TEXT NOT NULL DEFAULT '',
    rolled_back_at  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_agent_actions_conversation ON agent_actions(conversation_id, created_at);
CREATE INDEX idx_agent_actions_server ON agent_actions(server_id, created_at DESC);

CREATE TABLE agent_snapshots (
    id             TEXT PRIMARY KEY,
    action_id      TEXT NOT NULL REFERENCES agent_actions(id) ON DELETE CASCADE,
    server_id      TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    module         TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    before_data    TEXT NOT NULL DEFAULT '',
    after_data     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    rolled_back_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_agent_snapshots_action ON agent_snapshots(action_id);

CREATE TABLE agent_audit (
    id              TEXT PRIMARY KEY,
    server_id       TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL DEFAULT '',
    action_id       TEXT NOT NULL DEFAULT '',
    kind            TEXT NOT NULL,
    module          TEXT NOT NULL DEFAULT '',
    tool            TEXT NOT NULL DEFAULT '',
    summary         TEXT NOT NULL DEFAULT '',
    reason          TEXT NOT NULL DEFAULT '',
    decision        TEXT NOT NULL DEFAULT '',
    risk            TEXT NOT NULL DEFAULT '',
    before_data     TEXT NOT NULL DEFAULT '',
    after_data      TEXT NOT NULL DEFAULT '',
    result          TEXT NOT NULL DEFAULT '',
    error           TEXT NOT NULL DEFAULT '',
    health          TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL
);
CREATE INDEX idx_agent_audit_server ON agent_audit(server_id, created_at DESC);
