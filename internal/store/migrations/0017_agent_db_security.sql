-- 0017_agent_db_security.sql — Decora Chat sensitive blocklist and read audit metadata.

ALTER TABLE agent_server_settings ADD COLUMN sensitive_blocklist TEXT NOT NULL DEFAULT '[]';

ALTER TABLE agent_audit ADD COLUMN statement TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_audit ADD COLUMN rows_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE agent_audit ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
