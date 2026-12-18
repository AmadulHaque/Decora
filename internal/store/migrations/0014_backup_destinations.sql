-- 0014_backup_destinations.sql — server-folder, S3, Google Drive and local backup destinations.
-- Non-secret destination config lives here. Credentials live only in the OS keychain.

ALTER TABLE backup_jobs ADD COLUMN destination TEXT NOT NULL DEFAULT 'server';
ALTER TABLE backup_jobs ADD COLUMN s3_endpoint TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_jobs ADD COLUMN s3_region TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_jobs ADD COLUMN s3_bucket TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_jobs ADD COLUMN s3_prefix TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_jobs ADD COLUMN gdrive_folder_id TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_jobs ADD COLUMN s3_access_configured INTEGER NOT NULL DEFAULT 0;
ALTER TABLE backup_jobs ADD COLUMN gdrive_access_configured INTEGER NOT NULL DEFAULT 0;

UPDATE backup_jobs SET destination = CASE
    WHEN target_local_dir != '' AND target_remote_dir != '' THEN 'both'
    WHEN target_remote_dir != '' THEN 'server'
    ELSE 'local'
END;

ALTER TABLE backup_runs ADD COLUMN destination TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN destination_detail TEXT NOT NULL DEFAULT '';
ALTER TABLE backup_runs ADD COLUMN file_name TEXT NOT NULL DEFAULT '';
