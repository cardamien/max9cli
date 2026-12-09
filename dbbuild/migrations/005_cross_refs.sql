-- migrations/005_cross_refs.sql
-- Phase 1D: Cross-reference views and unified FTS

-- Drop existing views to allow re-creation on rebuild
DROP VIEW IF EXISTS object_full;
DROP VIEW IF EXISTS js_api_full;

-- Cross-reference view: object → all related data from every phase
CREATE VIEW object_full AS
SELECT
    o.name,
    o.module,
    o.category,
    o.digest,
    o.description_text,
    o.output_description,
    wo.description AS web_description,
    wo.output_description AS web_output_description,
    wo.source_url AS web_url,
    (SELECT COUNT(*) FROM help_patches hp WHERE hp.object_name = o.name) AS help_tab_count,
    (SELECT COUNT(*) FROM help_comments hc
     JOIN help_patches hp ON hc.help_patch_id = hp.id
     WHERE hp.object_name = o.name) AS help_comment_count,
    (SELECT GROUP_CONCAT(DISTINCT t.series)
     FROM tutorials t WHERE t.content LIKE '%' || o.name || '%') AS mentioned_in_tutorials
FROM objects o
LEFT JOIN web_objects wo ON o.name = wo.name AND LOWER(o.module) = LOWER(wo.module);

-- Cross-reference view: JS API class → summary with counts
CREATE VIEW js_api_full AS
SELECT
    c.name AS class_name,
    c.description,
    c.parent_class,
    c.category,
    (SELECT COUNT(*) FROM js_api_methods m WHERE m.class_name = c.name) AS method_count,
    (SELECT COUNT(*) FROM js_api_properties p WHERE p.class_name = c.name) AS property_count
FROM js_api_classes c;

-- Unified FTS across all content types
CREATE VIRTUAL TABLE IF NOT EXISTS unified_fts USING fts5(
    source_type,  -- 'object', 'jsapi', 'lom', 'tutorial', 'help', 'article'
    name,
    content,
    tokenize="unicode61 tokenchars '~.-'",
    prefix='2,3'
);

INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', '5');
