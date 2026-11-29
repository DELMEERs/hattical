CREATE TABLE IF NOT EXISTS snapshots (
 id TEXT PRIMARY KEY,
 started_at TEXT NOT NULL,
 payload BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS snapshots_time ON snapshots(started_at DESC, id);
CREATE TABLE IF NOT EXISTS osv_cache (
 cache_key TEXT PRIMARY KEY,
 checked_at TEXT NOT NULL,
 payload BLOB NOT NULL
);
PRAGMA user_version = 1;
