package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

type seedOption func(*sql.DB)

func withSchemaVersion(v int) seedOption {
	return func(db *sql.DB) {
		db.Exec("INSERT OR REPLACE INTO metadata VALUES ('schema_version', ?)", v)
	}
}

// seedTestDB creates a temp SQLite DB with the fixture schema and data.
// Returns the file path. Cleanup is automatic via t.TempDir().
func seedTestDB(t *testing.T, opts ...seedOption) string {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to create test db: %v", err)
	}
	defer db.Close()

	// Core tables
	db.Exec(`CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT)`)
	db.Exec(`INSERT INTO metadata VALUES ('schema_version', ?)`, ExpectedSchemaVersion)
	db.Exec(`INSERT INTO metadata VALUES ('build_date', '2026-03-13')`)

	db.Exec(`CREATE TABLE objects (
		name TEXT NOT NULL, module TEXT NOT NULL, category TEXT, kind TEXT,
		digest TEXT, description TEXT, description_text TEXT, search_text TEXT,
		inlets JSON, outlets JSON, arguments JSON, attributes JSON,
		methods JSON, constructors JSON, seealso JSON, tags JSON,
		output_description JSON, PRIMARY KEY (name, module))`)

	db.Exec(`CREATE TABLE articles (title TEXT PRIMARY KEY, section TEXT, description TEXT, headings JSON, content TEXT, source_file TEXT)`)
	db.Exec(`CREATE TABLE tutorials (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT, series TEXT, lesson_number INTEGER, description TEXT, content TEXT, source_url TEXT)`)
	db.Exec(`CREATE TABLE web_objects (name TEXT NOT NULL, module TEXT, description TEXT, output_description TEXT, source_url TEXT, PRIMARY KEY (name, module))`)

	db.Exec(`CREATE TABLE js_api_classes (name TEXT PRIMARY KEY, description TEXT, parent_class TEXT, category TEXT, source_url TEXT)`)
	db.Exec(`CREATE TABLE js_api_methods (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, signature TEXT, description TEXT, return_type TEXT, parameters TEXT)`)
	db.Exec(`CREATE TABLE js_api_properties (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, type TEXT, access TEXT, description TEXT)`)
	db.Exec(`CREATE TABLE lom_classes (name TEXT PRIMARY KEY, description TEXT, canonical_path TEXT, parent_class TEXT, source_url TEXT)`)
	db.Exec(`CREATE TABLE lom_properties (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, type TEXT, access TEXT, description TEXT)`)
	db.Exec(`CREATE TABLE lom_functions (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, signature TEXT, description TEXT)`)

	db.Exec(`CREATE TABLE help_patches (id INTEGER PRIMARY KEY AUTOINCREMENT, object_name TEXT, tab_name TEXT, tab_index INTEGER, digest TEXT, source_file TEXT)`)
	db.Exec(`CREATE TABLE help_comments (id INTEGER PRIMARY KEY AUTOINCREMENT, help_patch_id INTEGER, text TEXT, is_bubble INTEGER DEFAULT 0, x REAL, y REAL)`)

	db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS objects_fts USING fts5(name, digest, search_text, tokenize="unicode61 tokenchars '~.-'", prefix='2,3')`)
	db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS help_fts USING fts5(object_name, tab_name, comment_text, tokenize="unicode61 tokenchars '~.-'", prefix='2,3')`)
	db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS unified_fts USING fts5(source_type, name, content, tokenize="unicode61 tokenchars '~.-'", prefix='2,3')`)


	// Views
	db.Exec(`CREATE VIEW object_full AS SELECT o.name, o.module, o.category, o.digest, o.description_text, o.inlets, o.outlets, o.arguments, o.attributes, o.methods, o.seealso, o.output_description, wo.description AS web_description, wo.output_description AS web_output_description, wo.source_url AS web_url, (SELECT COUNT(*) FROM help_patches hp WHERE hp.object_name = o.name) AS help_tab_count, (SELECT COUNT(*) FROM help_comments hc JOIN help_patches hp ON hc.help_patch_id = hp.id WHERE hp.object_name = o.name) AS help_comment_count, '' AS mentioned_in_tutorials FROM objects o LEFT JOIN web_objects wo ON o.name = wo.name AND LOWER(o.module) = LOWER(wo.module)`)
	db.Exec(`CREATE VIEW js_api_full AS SELECT c.name AS class_name, c.description, c.parent_class, c.category, (SELECT COUNT(*) FROM js_api_methods m WHERE m.class_name = c.name) AS method_count, (SELECT COUNT(*) FROM js_api_properties p WHERE p.class_name = c.name) AS property_count FROM js_api_classes c`)

	// Seed fixture data
	seedFixtureData(db)

	// Apply options
	for _, opt := range opts {
		opt(db)
	}

	return dbPath
}

func seedFixtureData(db *sql.DB) {
	// Objects
	db.Exec(`INSERT INTO objects (name, module, category, digest, description_text, inlets, outlets, arguments, attributes, methods, constructors, seealso, tags, output_description) VALUES ('cycle~', 'msp', 'MSP', 'Sinusoidal oscillator', 'Sine wave oscillator', '[{"id":"0","name":"frequency","type":"signal/float","digest":"Set frequency"},{"id":"1","name":"phase","type":"signal/float","digest":"Phase offset"}]', '[{"name":"signal","type":"signal","digest":"Output signal"}]', '[{"name":"frequency","type":"float","optional":true}]', '[]', '[]', '[]', '[{"name":"saw~"},{"name":"rect~"},{"name":"tri~"}]', '[]', '[]')`)
	db.Exec(`INSERT INTO objects (name, module, category, digest, description_text, inlets, outlets, arguments, attributes, methods, constructors, seealso, tags, output_description) VALUES ('delay', 'max', 'Timing', 'Delay a bang', 'Delays a bang by a specified time', '[]', '[]', '[]', '[]', '[]', '[]', '[]', '[]', '[]')`)
	db.Exec(`INSERT INTO objects (name, module, category, digest, description_text, inlets, outlets, arguments, attributes, methods, constructors, seealso, tags, output_description) VALUES ('delay', 'gen-dsp', 'Math', 'Sample delay', 'Delays signal by N samples', '[]', '[]', '[]', '[]', '[]', '[]', '[]', '[]', '[]')`)
	db.Exec(`INSERT INTO objects (name, module, category, digest, description_text, inlets, outlets, arguments, attributes, methods, constructors, seealso, tags, output_description) VALUES ('live.dial', 'max', 'UI', 'Parameter dial', 'A dial for Live parameters', '[]', '[]', '[]', '[]', '[]', '[]', '[]', '[]', '[]')`)

	// Web objects
	db.Exec(`INSERT INTO web_objects (name, module, description, output_description, source_url) VALUES ('cycle~', 'MSP', 'A cosine oscillator', 'Cosine signal', 'https://docs.cycling74.com/reference/cycle~/')`)

	// Tutorials
	db.Exec(`INSERT INTO tutorials (title, series, lesson_number, description, content, source_url) VALUES ('MSP Synthesis Tutorial 5', 'msp-tutorials', 5, 'Frequency Modulation', 'This tutorial covers FM synthesis using cycle~ and related objects.', 'https://docs.cycling74.com/learn/msp/5')`)
	db.Exec(`INSERT INTO tutorials (title, series, lesson_number, description, content, source_url) VALUES ('Max Basics Tutorial 1', 'max-tutorials', 1, 'Getting Started', 'Introduction to patching in Max.', 'https://docs.cycling74.com/learn/max/1')`)

	// Articles
	db.Exec(`INSERT INTO articles (title, section, description, headings, content, source_file) VALUES ('Working with Audio', 'msp', 'Audio fundamentals', '["Overview"]', 'Audio in Max uses cycle~ and other signal objects.', 'audio.json')`)

	// Help
	db.Exec(`INSERT INTO help_patches (object_name, tab_name, tab_index, digest, source_file) VALUES ('cycle~', 'basic', 0, 'Basic usage', 'cycle~.maxhelp')`)
	db.Exec(`INSERT INTO help_patches (object_name, tab_name, tab_index, digest, source_file) VALUES ('cycle~', 'details', 1, 'Advanced', 'cycle~.maxhelp')`)
	db.Exec(`INSERT INTO help_comments (help_patch_id, text, is_bubble) VALUES (1, 'This outputs a cosine wave', 0)`)
	db.Exec(`INSERT INTO help_comments (help_patch_id, text, is_bubble) VALUES (1, 'Set frequency here', 1)`)
	db.Exec(`INSERT INTO help_comments (help_patch_id, text, is_bubble) VALUES (2, 'Phase offset details', 0)`)

	// Unified FTS
	db.Exec(`INSERT INTO unified_fts VALUES ('object', 'cycle~', 'Sine wave oscillator')`)
	db.Exec(`INSERT INTO unified_fts VALUES ('tutorial', 'MSP Synthesis Tutorial 5', 'FM synthesis using cycle~ and related objects')`)
	db.Exec(`INSERT INTO unified_fts VALUES ('article', 'Working with Audio', 'Audio in Max uses cycle~ and other signal objects')`)

	// JS API
	db.Exec(`INSERT INTO js_api_classes VALUES ('Patcher', 'The Patcher object', NULL, 'js', 'https://docs.cycling74.com/apiref/Patcher')`)
	db.Exec(`INSERT INTO js_api_methods (class_name, name, signature, description, return_type, parameters) VALUES ('Patcher', 'getnamed', 'getnamed(name)', 'Get object by scripting name', 'Maxobj', '[]')`)
	db.Exec(`INSERT INTO js_api_methods (class_name, name, signature, description, return_type, parameters) VALUES ('Patcher', 'remove', 'remove(obj)', 'Remove an object', 'void', '[]')`)
	db.Exec(`INSERT INTO js_api_properties (class_name, name, type, access, description) VALUES ('Patcher', 'name', 'string', 'read', 'Patcher name')`)

	// LOM
	db.Exec(`INSERT INTO lom_classes VALUES ('Song', 'The Song object', 'live_set', NULL, 'https://docs.cycling74.com/apiref/Song')`)
	db.Exec(`INSERT INTO lom_classes VALUES ('Track', 'A track in the song', 'live_set tracks N', 'Song', 'https://docs.cycling74.com/apiref/Track')`)
	db.Exec(`INSERT INTO lom_classes VALUES ('MixerDevice', 'Track mixer', 'live_set tracks N mixer_device', 'Track', '')`)
	db.Exec(`INSERT INTO lom_properties (class_name, name, type, access, description) VALUES ('Song', 'tempo', 'float', 'get/set', 'Song tempo in BPM')`)
	db.Exec(`INSERT INTO lom_properties (class_name, name, type, access, description) VALUES ('Track', 'name', 'string', 'get/set', 'Track name')`)
	db.Exec(`INSERT INTO lom_functions (class_name, name, signature, description) VALUES ('Song', 'stop_playing', 'stop_playing()', 'Stop playback')`)







	// Populate FTS indexes
	db.Exec(`INSERT INTO objects_fts (rowid, name, digest, search_text) SELECT rowid, name, digest, COALESCE(search_text, '') FROM objects`)
	db.Exec(`INSERT INTO help_fts (object_name, tab_name, comment_text) SELECT hp.object_name, hp.tab_name, hc.text FROM help_comments hc JOIN help_patches hp ON hc.help_patch_id = hp.id`)
}
