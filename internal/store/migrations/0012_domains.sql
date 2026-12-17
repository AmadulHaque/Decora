-- 0012_domains.sql — domain expiry tracking, SSL checks, lookups and alerts.

CREATE TABLE domains (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    registrar   TEXT NOT NULL DEFAULT '',
    expiry_date TEXT,
    auto_renew  TEXT NOT NULL DEFAULT 'unknown' CHECK (auto_renew IN ('on','off','unknown')),
    server_id   TEXT REFERENCES servers(id) ON DELETE SET NULL,
    site_name   TEXT NOT NULL DEFAULT '',
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_domains_expiry ON domains(expiry_date);
CREATE INDEX idx_domains_server ON domains(server_id);

CREATE TABLE domain_ssl_checks (
    id            TEXT PRIMARY KEY,
    domain_id     TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    checked_at    TEXT NOT NULL,
    ok            INTEGER NOT NULL DEFAULT 0,
    issuer        TEXT NOT NULL DEFAULT '',
    not_before    TEXT NOT NULL DEFAULT '',
    not_after     TEXT NOT NULL DEFAULT '',
    sans          TEXT NOT NULL DEFAULT '[]',
    error_message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_domain_ssl_checks_domain ON domain_ssl_checks(domain_id, checked_at DESC);

CREATE TABLE domain_lookups (
    id            TEXT PRIMARY KEY,
    domain_id     TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('rdap','whois','dns')),
    checked_at    TEXT NOT NULL,
    ok            INTEGER NOT NULL DEFAULT 0,
    payload       TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_domain_lookups_domain ON domain_lookups(domain_id, kind, checked_at DESC);

CREATE TABLE domain_alerts (
    id             TEXT PRIMARY KEY,
    domain_id      TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    kind           TEXT NOT NULL CHECK (kind IN ('domain','ssl')),
    threshold_days INTEGER NOT NULL,
    expiry_date    TEXT NOT NULL,
    fired_at       TEXT NOT NULL,
    dismissed_at   TEXT,
    UNIQUE(domain_id, kind, threshold_days, expiry_date)
);
CREATE INDEX idx_domain_alerts_domain ON domain_alerts(domain_id, fired_at DESC);
