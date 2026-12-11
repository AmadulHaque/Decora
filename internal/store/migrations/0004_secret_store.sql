-- 0004_secret_store.sql — server credentials move to the OS keychain.
-- Plaintext password/key_passphrase columns stay for migration compatibility
-- but are nulled after the secrets are written to the keychain.

ALTER TABLE servers ADD COLUMN use_agent INTEGER NOT NULL DEFAULT 0 CHECK (use_agent IN (0,1));
ALTER TABLE servers ADD COLUMN has_secret INTEGER NOT NULL DEFAULT 0 CHECK (has_secret IN (0,1));

UPDATE servers
SET has_secret = CASE
    WHEN COALESCE(password, '') <> '' OR COALESCE(key_passphrase, '') <> '' THEN 1
    ELSE 0
END;
