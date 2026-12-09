-- schema.sql — Max Knowledge Database DDL
-- Run via: sqlite3 max_objects.db < schema.sql

CREATE TABLE IF NOT EXISTS objects (
    name TEXT NOT NULL,
    module TEXT NOT NULL,
    category TEXT,
    kind TEXT,
    digest TEXT,
    description TEXT,
    description_text TEXT,
    inlets JSON,
    outlets JSON,
    arguments JSON,
    attributes JSON,
    methods JSON,
    constructors JSON,
    seealso JSON,
    tags JSON,
    PRIMARY KEY (name, module)
);

CREATE TABLE IF NOT EXISTS articles (
    title TEXT PRIMARY KEY,
    section TEXT,
    description TEXT,
    headings JSON,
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

-- FTS5 virtual tables — created AFTER data population
-- See build script for CREATE VIRTUAL TABLE and rebuild commands
