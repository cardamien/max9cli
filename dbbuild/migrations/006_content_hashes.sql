-- migrations/006_content_hashes.sql
-- Phase 1E: Content hashing for incremental rebuilds

CREATE TABLE IF NOT EXISTS content_hashes (
    source_key TEXT PRIMARY KEY,  -- URL or file:// path
    content_hash TEXT NOT NULL,   -- SHA-256
    updated_at TEXT               -- ISO 8601
);

INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', '6');
