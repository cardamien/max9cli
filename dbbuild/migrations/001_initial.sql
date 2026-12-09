-- migrations/001_initial.sql
-- Captures the current schema as migration 001.
-- This migration is never actually run on existing DBs (they're already at this state).
-- It exists for documentation and fresh-build scenarios.

CREATE TABLE IF NOT EXISTS objects (
    name TEXT NOT NULL,
    module TEXT NOT NULL DEFAULT '',
    category TEXT,
    kind TEXT,
    digest TEXT,
    description TEXT,
    description_text TEXT,
    search_text TEXT,
    inlets TEXT,
    outlets TEXT,
    arguments TEXT,
    attributes TEXT,
    methods TEXT,
    constructors TEXT,
    seealso TEXT,
    tags TEXT,
    PRIMARY KEY (name, module)
);

CREATE TABLE IF NOT EXISTS articles (
    title TEXT PRIMARY KEY,
    section TEXT,
    description TEXT,
    headings TEXT,
    content TEXT,
    source_file TEXT
);

CREATE TABLE IF NOT EXISTS metadata (
    key TEXT PRIMARY KEY,
    value TEXT
);

CREATE INDEX IF NOT EXISTS idx_objects_module ON objects(module);
CREATE INDEX IF NOT EXISTS idx_objects_category ON objects(category);
CREATE INDEX IF NOT EXISTS idx_articles_section ON articles(section);

INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', '1');
