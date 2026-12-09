-- Migration 009: Content backfill schema additions
-- Adds missing columns, indexes, and tables for the content backfill pipeline.

-- Add return_type and parameters to lom_functions
ALTER TABLE lom_functions ADD COLUMN return_type TEXT;
ALTER TABLE lom_functions ADD COLUMN parameters TEXT;

-- Add discussion column to objects
ALTER TABLE objects ADD COLUMN discussion TEXT;

-- Add web section columns to web_objects
ALTER TABLE web_objects ADD COLUMN web_arguments JSON;
ALTER TABLE web_objects ADD COLUMN web_messages JSON;
ALTER TABLE web_objects ADD COLUMN web_attributes JSON;

-- Add missing indexes for help table JOINs
CREATE INDEX IF NOT EXISTS idx_help_comments_patch ON help_comments(help_patch_id);
CREATE INDEX IF NOT EXISTS idx_help_connections_patch ON help_connections(help_patch_id);

-- Add object_aliases table for operator symbol mapping
CREATE TABLE IF NOT EXISTS object_aliases (
    alias TEXT NOT NULL,
    canonical_name TEXT NOT NULL,
    PRIMARY KEY (alias)
);

-- Bump schema version
INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', '9');
