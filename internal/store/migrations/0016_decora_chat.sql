-- 0016_decora_chat.sql — Decora Chat owner rules and pagination indexes.

CREATE TABLE agent_rules (
    id         TEXT PRIMARY KEY,
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL DEFAULT 'want',
    body       TEXT NOT NULL,
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_agent_rules_server ON agent_rules(server_id, position, created_at);
