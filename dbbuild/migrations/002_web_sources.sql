-- migrations/002_web_sources.sql
-- Phase 1A: Web-sourced documentation tables

-- JS API reference tables
CREATE TABLE IF NOT EXISTS js_api_classes (
    name TEXT PRIMARY KEY,
    description TEXT,
    parent_class TEXT,
    category TEXT NOT NULL DEFAULT 'js',  -- 'js', 'lom', or 'nodeformax'
    source_url TEXT
);

CREATE TABLE IF NOT EXISTS js_api_methods (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_name TEXT NOT NULL REFERENCES js_api_classes(name),
    name TEXT NOT NULL,
    signature TEXT,
    description TEXT,
    return_type TEXT,
    parameters TEXT,  -- JSON array of {name, type, optional, description}
    UNIQUE(class_name, name)
);

CREATE TABLE IF NOT EXISTS js_api_properties (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_name TEXT NOT NULL REFERENCES js_api_classes(name),
    name TEXT NOT NULL,
    type TEXT,
    access TEXT,  -- 'read' | 'write' | 'readwrite'
    description TEXT,
    UNIQUE(class_name, name)
);

-- Live Object Model tables
CREATE TABLE IF NOT EXISTS lom_classes (
    name TEXT PRIMARY KEY,
    description TEXT,
    canonical_path TEXT,
    parent_class TEXT,
    source_url TEXT
);

CREATE TABLE IF NOT EXISTS lom_properties (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_name TEXT NOT NULL REFERENCES lom_classes(name),
    name TEXT NOT NULL,
    type TEXT,
    access TEXT,  -- 'get' | 'set' | 'get/set' | 'observe'
    description TEXT,
    UNIQUE(class_name, name)
);

CREATE TABLE IF NOT EXISTS lom_functions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_name TEXT NOT NULL REFERENCES lom_classes(name),
    name TEXT NOT NULL,
    signature TEXT,
    description TEXT,
    UNIQUE(class_name, name)
);

-- Tutorials
CREATE TABLE IF NOT EXISTS tutorials (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    series TEXT,
    lesson_number INTEGER,
    description TEXT,
    content TEXT,
    source_url TEXT,
    UNIQUE(title, series)
);

-- Web-sourced object reference enrichment
CREATE TABLE IF NOT EXISTS web_objects (
    name TEXT NOT NULL,
    module TEXT,
    description TEXT,
    output_description TEXT,
    source_url TEXT,
    PRIMARY KEY (name, module)
);

-- Web-sourced userguide enrichment
CREATE TABLE IF NOT EXISTS web_articles (
    title TEXT PRIMARY KEY,
    section TEXT,
    description TEXT,
    content TEXT,
    source_url TEXT
);

-- FTS5 indexes for new tables
CREATE VIRTUAL TABLE IF NOT EXISTS js_api_fts USING fts5(
    class_name, method_name, description,
    tokenize="unicode61 tokenchars '~.-'",
    prefix='2,3'
);

CREATE VIRTUAL TABLE IF NOT EXISTS lom_fts USING fts5(
    class_name, property_name, description,
    tokenize="unicode61 tokenchars '~.-'",
    prefix='2,3'
);

CREATE VIRTUAL TABLE IF NOT EXISTS tutorials_fts USING fts5(
    title, content,
    tokenize="unicode61 tokenchars '~.-'",
    prefix='2,3'
);

-- Schema version
INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', '2');
