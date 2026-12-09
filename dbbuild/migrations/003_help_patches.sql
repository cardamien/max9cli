-- migrations/003_help_patches.sql
-- Phase 1B: Help patch content tables

CREATE TABLE IF NOT EXISTS help_patches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    object_name TEXT NOT NULL,     -- which object this help file documents
    tab_name TEXT NOT NULL,        -- "basic", "details", "appearance", etc.
    tab_index INTEGER,
    digest TEXT,                   -- tab-level summary if available
    source_file TEXT NOT NULL,     -- e.g., "cycle~.maxhelp"
    UNIQUE(object_name, tab_name)
);

CREATE TABLE IF NOT EXISTS help_comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    help_patch_id INTEGER NOT NULL REFERENCES help_patches(id),
    text TEXT NOT NULL,
    is_bubble INTEGER DEFAULT 0,  -- bubble comments are inline explanations
    x REAL,
    y REAL
);

CREATE TABLE IF NOT EXISTS help_examples (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    help_patch_id INTEGER NOT NULL REFERENCES help_patches(id),
    object_class TEXT NOT NULL,    -- resolved class name
    object_text TEXT,              -- full boxtext (e.g., "cycle~ 440")
    attributes TEXT,               -- JSON of configured attributes
    x REAL,
    y REAL
);

CREATE TABLE IF NOT EXISTS help_connections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    help_patch_id INTEGER NOT NULL REFERENCES help_patches(id),
    src_class TEXT NOT NULL,
    src_outlet INTEGER,
    dst_class TEXT NOT NULL,
    dst_inlet INTEGER
);

CREATE VIRTUAL TABLE IF NOT EXISTS help_fts USING fts5(
    object_name, tab_name, comment_text,
    tokenize="unicode61 tokenchars '~.-'",
    prefix='2,3'
);

CREATE INDEX IF NOT EXISTS idx_help_object ON help_patches(object_name);
CREATE INDEX IF NOT EXISTS idx_help_examples_class ON help_examples(object_class);

INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', '3');
