ALTER TABLE tasks ADD COLUMN mode TEXT NOT NULL DEFAULT 'download';
INSERT OR IGNORE INTO schema_version(version) VALUES(2);
