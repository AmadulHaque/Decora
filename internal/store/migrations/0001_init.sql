-- 0001_init.sql — core schema for Daystack
-- Amounts: INTEGER poisha. Dates: TEXT YYYY-MM-DD. Timestamps: TEXT ISO-8601 UTC.

CREATE TABLE accounts (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    type            TEXT NOT NULL CHECK (type IN ('cash','mobile','bank','card','other')),
    provider        TEXT,
    identifier      TEXT,
    opening_balance INTEGER NOT NULL DEFAULT 0,
    currency        TEXT NOT NULL DEFAULT 'BDT',
    is_archived     INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0,1)),
    sort_order      INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
CREATE INDEX idx_accounts_archived ON accounts(is_archived, sort_order);

CREATE TABLE categories (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('income','expense','transfer')),
    icon        TEXT,
    color       TEXT NOT NULL DEFAULT '#64748b',
    is_system   INTEGER NOT NULL DEFAULT 0 CHECK (is_system IN (0,1)),
    is_archived INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0,1)),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    UNIQUE (kind, name)
);

CREATE TABLE people (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    phone      TEXT,
    note       TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE loans (
    id                TEXT PRIMARY KEY,
    person_id         TEXT NOT NULL REFERENCES people(id),
    direction         TEXT NOT NULL CHECK (direction IN ('receivable','payable')),
    principal         INTEGER NOT NULL CHECK (principal > 0),
    date              TEXT NOT NULL,
    account_id        TEXT NOT NULL REFERENCES accounts(id),
    due_date          TEXT,
    status            TEXT NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active','partial','repaid','written_off','overdue')),
    note              TEXT,
    written_off_at    TEXT,
    write_off_reason  TEXT,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    deleted_at        TEXT
);
CREATE INDEX idx_loans_person ON loans(person_id);
CREATE INDEX idx_loans_direction ON loans(direction, status);

CREATE TABLE loan_installments (
    id        TEXT PRIMARY KEY,
    loan_id   TEXT NOT NULL REFERENCES loans(id) ON DELETE CASCADE,
    seq       INTEGER NOT NULL,
    due_date  TEXT NOT NULL,
    amount    INTEGER NOT NULL CHECK (amount > 0),
    UNIQUE (loan_id, seq)
);
CREATE INDEX idx_installments_due ON loan_installments(due_date);

CREATE TABLE bills (
    id                    TEXT PRIMARY KEY,
    name                  TEXT NOT NULL,
    amount                INTEGER NOT NULL CHECK (amount > 0),
    account_id            TEXT REFERENCES accounts(id),
    category_id           TEXT REFERENCES categories(id),
    recurrence            TEXT NOT NULL CHECK (recurrence IN ('monthly','weekly','once')),
    due_day               INTEGER CHECK (due_day BETWEEN 1 AND 31),
    due_date              TEXT,
    reminder_days_before  INTEGER NOT NULL DEFAULT 3 CHECK (reminder_days_before BETWEEN 0 AND 30),
    is_active             INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
    last_paid_at          TEXT,
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL
);

CREATE TABLE transactions (
    id            TEXT PRIMARY KEY,
    kind          TEXT NOT NULL CHECK (kind IN (
                      'income','expense','transfer','adjustment',
                      'loan_out','loan_in','loan_repayment_in','loan_repayment_out')),
    direction     TEXT CHECK (direction IN ('in','out')),
    amount        INTEGER NOT NULL CHECK (amount > 0),
    date          TEXT NOT NULL,
    account_id    TEXT NOT NULL REFERENCES accounts(id),
    to_account_id TEXT REFERENCES accounts(id),
    category_id   TEXT REFERENCES categories(id),
    person_id     TEXT REFERENCES people(id),
    loan_id       TEXT REFERENCES loans(id),
    bill_id       TEXT REFERENCES bills(id),
    note          TEXT,
    reversal_of   TEXT REFERENCES transactions(id),
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    deleted_at    TEXT,
    CHECK (kind <> 'transfer' OR (to_account_id IS NOT NULL AND to_account_id <> account_id)),
    CHECK (kind <> 'adjustment' OR direction IS NOT NULL),
    CHECK (kind NOT LIKE 'loan%' OR (loan_id IS NOT NULL AND person_id IS NOT NULL))
);
CREATE INDEX idx_tx_date      ON transactions(date);
CREATE INDEX idx_tx_account   ON transactions(account_id, date);
CREATE INDEX idx_tx_to        ON transactions(to_account_id, date);
CREATE INDEX idx_tx_category  ON transactions(category_id, date);
CREATE INDEX idx_tx_kind      ON transactions(kind, date);
CREATE INDEX idx_tx_loan      ON transactions(loan_id);
CREATE INDEX idx_tx_deleted   ON transactions(deleted_at);

CREATE TABLE loan_payments (
    id             TEXT PRIMARY KEY,
    loan_id        TEXT NOT NULL REFERENCES loans(id),
    amount         INTEGER NOT NULL CHECK (amount > 0),
    date           TEXT NOT NULL,
    account_id     TEXT NOT NULL REFERENCES accounts(id),
    transaction_id TEXT NOT NULL UNIQUE REFERENCES transactions(id) ON DELETE CASCADE,
    note           TEXT,
    created_at     TEXT NOT NULL,
    deleted_at     TEXT
);
CREATE INDEX idx_payments_loan ON loan_payments(loan_id, date);

CREATE TABLE goals (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL,
    target_amount        INTEGER NOT NULL CHECK (target_amount > 0),
    target_date          TEXT,
    account_id           TEXT REFERENCES accounts(id),
    monthly_contribution INTEGER,
    is_archived          INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0,1)),
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL
);

CREATE TABLE goal_contributions (
    id         TEXT PRIMARY KEY,
    goal_id    TEXT NOT NULL REFERENCES goals(id) ON DELETE CASCADE,
    account_id TEXT NOT NULL REFERENCES accounts(id),
    amount     INTEGER NOT NULL CHECK (amount > 0),
    date       TEXT NOT NULL,
    note       TEXT,
    created_at TEXT NOT NULL,
    deleted_at TEXT
);
CREATE INDEX idx_contrib_goal ON goal_contributions(goal_id);

CREATE TABLE budgets (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    category_id  TEXT REFERENCES categories(id),
    period       TEXT NOT NULL CHECK (period IN ('monthly','weekly','custom','event','yearly')),
    limit_amount INTEGER NOT NULL CHECK (limit_amount > 0),
    start_date   TEXT NOT NULL,
    end_date     TEXT,
    is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- Default categories (Bangladeshi everyday life).
INSERT INTO categories (id, name, kind, icon, color, is_system, sort_order, created_at) VALUES
    ('cat-exp-rent',          'বাসা ভাড়া',                    'expense', 'home',        '#7c3aed', 1, 1,  datetime('now')),
    ('cat-exp-grocery',       'বাজার ও মুদি',                  'expense', 'cart',        '#16a34a', 1, 2,  datetime('now')),
    ('cat-exp-food',          'খাবার ও রেস্টুরেন্ট',          'expense', 'utensils',    '#ea580c', 1, 3,  datetime('now')),
    ('cat-exp-transport',     'যাতায়াত',                       'expense', 'bus',         '#0284c7', 1, 4,  datetime('now')),
    ('cat-exp-utilities',     'বিদ্যুৎ / গ্যাস / পানি',        'expense', 'bolt',        '#ca8a04', 1, 5,  datetime('now')),
    ('cat-exp-internet',      'ইন্টারনেট বিল',                  'expense', 'wifi',        '#2563eb', 1, 6,  datetime('now')),
    ('cat-exp-mobile',        'মোবাইল রিচার্জ',                'expense', 'phone',       '#0891b2', 1, 7,  datetime('now')),
    ('cat-exp-health',        'চিকিৎসা ও ওষুধ',                'expense', 'heart',       '#dc2626', 1, 8,  datetime('now')),
    ('cat-exp-education',     'শিক্ষা ও টিউশন',                'expense', 'book',        '#4f46e5', 1, 9,  datetime('now')),
    ('cat-exp-clothing',      'পোশাক',                          'expense', 'shirt',       '#db2777', 1, 10, datetime('now')),
    ('cat-exp-family',        'পরিবারকে পাঠানো',               'expense', 'send',        '#9333ea', 1, 11, datetime('now')),
    ('cat-exp-charity',       'দান ও যাকাত',                   'expense', 'hand-heart',  '#15803d', 1, 12, datetime('now')),
    ('cat-exp-entertainment', 'বিনোদন',                         'expense', 'film',        '#c026d3', 1, 13, datetime('now')),
    ('cat-exp-charges',       'চার্জ ও ফি',                     'expense', 'receipt',     '#64748b', 1, 14, datetime('now')),
    ('cat-exp-other',         'অন্যান্য',                       'expense', 'dots',        '#64748b', 1, 15, datetime('now')),
    ('cat-inc-salary',        'বেতন',                           'income',  'wallet',      '#15803d', 1, 1,  datetime('now')),
    ('cat-inc-business',      'ব্যবসা / দোকান',                 'income',  'store',       '#0d9488', 1, 2,  datetime('now')),
    ('cat-inc-freelance',     'ফ্রিল্যান্সিং',                  'income',  'laptop',      '#0284c7', 1, 3,  datetime('now')),
    ('cat-inc-tuition',       'টিউশন',                          'income',  'graduation',  '#4f46e5', 1, 4,  datetime('now')),
    ('cat-inc-rent',          'বাড়ি ভাড়া থেকে আয়',            'income',  'building',    '#9333ea', 1, 5,  datetime('now')),
    ('cat-inc-family',        'পরিবার থেকে পাওয়া',             'income',  'users',       '#db2777', 1, 6,  datetime('now')),
    ('cat-inc-bonus',         'বোনাস / কমিশন',                  'income',  'gift',        '#ca8a04', 1, 7,  datetime('now')),
    ('cat-inc-other',         'অন্যান্য',                       'income',  'dots',        '#64748b', 1, 8,  datetime('now')),
    ('cat-tr-own',            'নিজের অ্যাকাউন্টে স্থানান্তর',  'transfer', 'transfer',   '#0f766e', 1, 1,  datetime('now'));
