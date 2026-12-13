INSERT INTO finance_sync_outbox (entity, row_id, op, created_at)
SELECT 'loans', id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
FROM loans
WHERE (SELECT value FROM settings WHERE key = 'finance_storage') = 'google';

INSERT INTO finance_sync_outbox (entity, row_id, op, created_at)
SELECT 'budgets', id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
FROM budgets
WHERE (SELECT value FROM settings WHERE key = 'finance_storage') = 'google';

INSERT INTO finance_sync_outbox (entity, row_id, op, created_at)
SELECT 'bills', id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
FROM bills
WHERE (SELECT value FROM settings WHERE key = 'finance_storage') = 'google';

INSERT INTO finance_sync_outbox (entity, row_id, op, created_at)
SELECT 'goals', id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
FROM goals
WHERE (SELECT value FROM settings WHERE key = 'finance_storage') = 'google';
