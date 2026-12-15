CREATE TABLE note_folders (
    id               TEXT PRIMARY KEY,
    parent_folder_id TEXT REFERENCES note_folders(id) ON DELETE SET NULL,
    name             TEXT NOT NULL,
    sort_order       INTEGER NOT NULL DEFAULT 0,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX idx_note_folders_parent ON note_folders(parent_folder_id, sort_order);

ALTER TABLE notes ADD COLUMN folder_id TEXT REFERENCES note_folders(id) ON DELETE SET NULL;
