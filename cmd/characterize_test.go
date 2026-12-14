package cmd

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cardamien/max9cli/db"
	"github.com/Cardamien/max9cli/transport"
	_ "modernc.org/sqlite"
)

func seedCmdTestDB(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "knowledge.db")
	conn, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	stmts := []string{
		`CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT)`,
		fmt.Sprintf(`INSERT INTO metadata VALUES ('schema_version', '%d')`, db.ExpectedSchemaVersion),
		`INSERT INTO metadata VALUES ('build_date', '2026-12-01')`,
		`INSERT INTO metadata VALUES ('max_version', '9.2.1')`,
		`CREATE TABLE objects (name TEXT NOT NULL, module TEXT NOT NULL, category TEXT, kind TEXT, digest TEXT, description TEXT, description_text TEXT, search_text TEXT, inlets JSON, outlets JSON, arguments JSON, attributes JSON, methods JSON, constructors JSON, seealso JSON, tags JSON, output_description JSON, PRIMARY KEY (name, module))`,
		`CREATE TABLE articles (title TEXT PRIMARY KEY, section TEXT, description TEXT, headings JSON, content TEXT, source_file TEXT)`,
		`CREATE TABLE tutorials (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT, series TEXT, lesson_number INTEGER, description TEXT, content TEXT, source_url TEXT)`,
		`CREATE TABLE web_objects (name TEXT NOT NULL, module TEXT, description TEXT, output_description TEXT, source_url TEXT, PRIMARY KEY (name, module))`,
		`CREATE TABLE js_api_classes (name TEXT PRIMARY KEY, description TEXT, parent_class TEXT, category TEXT, source_url TEXT)`,
		`CREATE TABLE js_api_methods (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, signature TEXT, description TEXT, return_type TEXT, parameters TEXT)`,
		`CREATE TABLE js_api_properties (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, type TEXT, access TEXT, description TEXT)`,
		`CREATE TABLE lom_classes (name TEXT PRIMARY KEY, description TEXT, canonical_path TEXT, parent_class TEXT, source_url TEXT)`,
		`CREATE TABLE lom_properties (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, type TEXT, access TEXT, description TEXT)`,
		`CREATE TABLE lom_functions (id INTEGER PRIMARY KEY AUTOINCREMENT, class_name TEXT, name TEXT, signature TEXT, description TEXT)`,
		`CREATE TABLE help_patches (id INTEGER PRIMARY KEY AUTOINCREMENT, object_name TEXT, tab_name TEXT, tab_index INTEGER, digest TEXT, source_file TEXT)`,
		`CREATE TABLE help_comments (id INTEGER PRIMARY KEY AUTOINCREMENT, help_patch_id INTEGER, text TEXT, is_bubble INTEGER DEFAULT 0, x REAL, y REAL)`,
		`CREATE VIRTUAL TABLE objects_fts USING fts5(name, digest, search_text, tokenize="unicode61 tokenchars '~.-'", prefix='2,3')`,
		`CREATE VIRTUAL TABLE help_fts USING fts5(object_name, tab_name, comment_text, tokenize="unicode61 tokenchars '~.-'", prefix='2,3')`,
		`CREATE VIRTUAL TABLE device_code_fts USING fts5(code_text, content='device_code', content_rowid='code_id', tokenize="unicode61 tokenchars '~._'", prefix='2,3')`,
		`CREATE VIRTUAL TABLE unified_fts USING fts5(source_type, name, content, tokenize="unicode61 tokenchars '~.-'", prefix='2,3')`,
		`CREATE TABLE devices (device_id INTEGER PRIMARY KEY, name TEXT, source_path TEXT UNIQUE, source_type TEXT, author TEXT, device_category TEXT, max_version TEXT, dimensions TEXT, scan_date TEXT, status TEXT DEFAULT 'active', has_gen BOOLEAN DEFAULT 0, has_jsui BOOLEAN DEFAULT 0, has_poly BOOLEAN DEFAULT 0, has_mc BOOLEAN DEFAULT 0, has_bpatcher BOOLEAN DEFAULT 0, nesting_depth INTEGER DEFAULT 0)`,
		`CREATE TABLE device_objects (object_id INTEGER PRIMARY KEY, device_id INTEGER, file_id INTEGER, max_id TEXT, maxclass TEXT, resolved_class TEXT, text TEXT, varname TEXT, nesting_path TEXT, nesting_depth INTEGER, position_x REAL, position_y REAL, in_presentation BOOLEAN, presentation_x REAL, presentation_y REAL, presentation_w REAL, presentation_h REAL, num_inlets INTEGER, num_outlets INTEGER)`,
		`CREATE TABLE device_connections (connection_id INTEGER PRIMARY KEY, device_id INTEGER, file_id INTEGER, source_object_id INTEGER, source_outlet INTEGER, dest_object_id INTEGER, dest_inlet INTEGER, nesting_path TEXT)`,
		`CREATE TABLE device_parameters (param_id INTEGER PRIMARY KEY, device_id INTEGER, object_id INTEGER, param_longname TEXT, param_shortname TEXT, param_type INTEGER, param_min REAL, param_max REAL, param_default REAL, param_exponent REAL, param_steps INTEGER, param_unitstyle INTEGER, param_enum TEXT)`,
		`CREATE TABLE device_code (code_id INTEGER PRIMARY KEY, device_id INTEGER, file_id INTEGER, object_id INTEGER, code_type TEXT, code_subtype TEXT, code_text TEXT, line_count INTEGER, source_file TEXT)`,
		`CREATE TABLE device_send_receive (sr_id INTEGER PRIMARY KEY, device_id INTEGER, object_id INTEGER, direction TEXT, channel_name TEXT, nesting_path TEXT)`,
		`CREATE TABLE device_domains (device_id INTEGER, domain TEXT, confidence TEXT, evidence TEXT, PRIMARY KEY (device_id, domain))`,
		`CREATE VIEW js_api_full AS SELECT c.name AS class_name, c.description, c.parent_class, c.category, (SELECT COUNT(*) FROM js_api_methods m WHERE m.class_name = c.name) AS method_count, (SELECT COUNT(*) FROM js_api_properties p WHERE p.class_name = c.name) AS property_count FROM js_api_classes c`,
		`CREATE VIEW device_summary AS SELECT d.*, (SELECT COUNT(*) FROM device_objects WHERE device_id = d.device_id) AS object_count, (SELECT COUNT(*) FROM device_connections WHERE device_id = d.device_id) AS connection_count, (SELECT COUNT(*) FROM device_parameters WHERE device_id = d.device_id) AS param_count, (SELECT COUNT(*) FROM device_code WHERE device_id = d.device_id) AS code_block_count, (SELECT GROUP_CONCAT(domain, ', ') FROM device_domains WHERE device_id = d.device_id) AS domains FROM devices d`,
		`CREATE VIEW channel_usage AS SELECT channel_name, device_id, SUM(CASE WHEN direction = 'send' THEN 1 ELSE 0 END) AS senders, SUM(CASE WHEN direction = 'receive' THEN 1 ELSE 0 END) AS receivers FROM device_send_receive GROUP BY channel_name, device_id`,
		`INSERT INTO objects (name, module, category, digest, description_text, inlets, outlets, arguments, attributes, methods, seealso, output_description) VALUES ('cycle~', 'msp', 'MSP', 'Sinusoidal oscillator', 'Sine wave', '[{"id":"0","type":"signal/float"}]', '[{"type":"signal"}]', '[]', '[]', '[]', '[]', '[]')`,
		`INSERT INTO objects_fts (rowid, name, digest, search_text) SELECT rowid, name, digest, '' FROM objects`,
		`INSERT INTO tutorials (title, series, lesson_number, description, content, source_url) VALUES ('Synth 1', 'msp', 1, 'Oscillators', 'Using cycle~ for FM.', '')`,
		`INSERT INTO articles (title, section, description, headings, content, source_file) VALUES ('Audio Basics', 'msp', 'Intro', '[]', 'Audio guide text.', 'a.json')`,
		`INSERT INTO unified_fts VALUES ('object', 'cycle~', 'Sinusoidal oscillator')`,
		`INSERT INTO help_patches (object_name, tab_name, tab_index, digest, source_file) VALUES ('cycle~', 'basic', 0, 'Basic tab', 'cycle~.maxhelp')`,
		`INSERT INTO help_comments (help_patch_id, text, is_bubble) VALUES (1, 'Oscillator frequency comment', 0)`,
		`INSERT INTO help_fts (object_name, tab_name, comment_text) VALUES ('cycle~', 'basic', 'Oscillator frequency comment')`,
		`INSERT INTO js_api_classes VALUES ('Patcher', 'Patcher class', NULL, 'js', '')`,
		`INSERT INTO js_api_methods (class_name, name, signature, description, return_type, parameters) VALUES ('Patcher', 'getnamed', 'getnamed(name)', 'Find box', 'Maxobj', '[]')`,
		`INSERT INTO lom_classes VALUES ('Song', 'Song class', 'live_set', '', '')`,
		`INSERT INTO lom_classes VALUES ('Track', 'Track class', 'live_set tracks N', 'Song', '')`,
		`INSERT INTO devices (device_id, name, source_path, source_type, device_category, scan_date, has_gen) VALUES (1, 'TestSynth', '/tmp/s', 'amxd', 'instrument', '2026-12-01', 1)`,
		`INSERT INTO device_objects (object_id, device_id, file_id, maxclass, resolved_class, text) VALUES (1, 1, 1, 'newobj', 'cycle~', 'cycle~ 440')`,
		`INSERT INTO device_objects (object_id, device_id, file_id, maxclass, resolved_class, text) VALUES (2, 1, 1, 'newobj', 'dac~', 'dac~')`,
		`INSERT INTO device_connections (device_id, file_id, source_object_id, source_outlet, dest_object_id, dest_inlet, nesting_path) VALUES (1, 1, 1, 0, 2, 0, '')`,
		`INSERT INTO device_parameters (device_id, object_id, param_longname, param_shortname, param_type, param_min, param_max, param_default, param_unitstyle) VALUES (1, 1, 'Cutoff', 'Cut', 0, 20, 20000, 1000, 3)`,
		`INSERT INTO device_code (code_id, device_id, code_type, code_subtype, code_text, line_count) VALUES (1, 1, 'genexpr', 'codebox', 'out1 = in1;', 1)`,
		`INSERT INTO device_code_fts(device_code_fts) VALUES('rebuild')`,
		`INSERT INTO device_send_receive (device_id, object_id, direction, channel_name, nesting_path) VALUES (1, 1, 'send', 'bus1', '')`,
		`INSERT INTO device_domains VALUES (1, 'synthesis', 'high', 'cycle~')`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return p
}

func TestSendBatchChunkedMultiChunkAndErrorRemapping(t *testing.T) {
	oldBudget := chunkBudget
	oldSend := sendFunc
	chunkBudget = 2
	defer func() { chunkBudget = oldBudget; sendFunc = oldSend }()

	ops := []batchOp{
		{Action: "get_avoid_rect_position", Params: map[string]any{}},
		{Action: "add_object", Params: map[string]any{"obj_type": "cycle~", "varname": "a"}},
		{Action: "add_object", Params: map[string]any{"obj_type": "cycle~", "varname": "b"}},
		{Action: "add_object", Params: map[string]any{"obj_type": "bogus", "varname": "c"}},
		{Action: "add_object", Params: map[string]any{"obj_type": "cycle~", "varname": "d"}},
	}

	// Happy path across 2 chunks (replace bogus with cycle~).
	happyOps := append([]batchOp(nil), ops...)
	happyOps[3] = batchOp{Action: "add_object", Params: map[string]any{"obj_type": "cycle~", "varname": "c"}}
	f := newFakeMax()
	sendFunc = f.send
	resp, nChunks, err := sendBatchChunked(happyOps)
	if err != nil || !resp.Success || nChunks != 2 {
		t.Fatalf("happy chunked = resp:%+v chunks:%d err:%v", resp, nChunks, err)
	}
	if got := batchCompleted(resp); got != 5 {
		t.Fatalf("completed = %d, want 5", got)
	}

	// Error in chunk 2 at local index 1 ("bogus") remaps to original index 3.
	f2 := newFakeMax()
	sendFunc = f2.send
	resp, nChunks, err = sendBatchChunked(ops)
	if err != nil || !resp.Success || nChunks != 2 {
		t.Fatalf("error chunked = resp:%+v chunks:%d err:%v", resp, nChunks, err)
	}
	res := resp.Result.(map[string]any)
	errs := res["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("want 1 error, got %+v", errs)
	}
	em := errs[0].(map[string]any)
	if em["index"] != float64(3) {
		t.Fatalf("remapped error index = %v, want 3", em["index"])
	}

	// Transport error stops immediately.
	sendFunc = func(_, _, _ string, _ map[string]any) (*transport.Response, error) {
		return nil, errors.New("socket broken")
	}
	if _, _, err := sendBatchChunked(ops); err == nil {
		t.Fatal("expected transport error")
	}
}

func TestValidateAddObjectTraitsAndWarnings(t *testing.T) {
	if err := validateAddObject("times~", nil); err == nil || !strings.Contains(err.Error(), "WRONG OBJECT") {
		t.Fatalf("times~ err = %v", err)
	}
	if err := validateAddObject("biquad~", []string{"1.", "0."}); err == nil || !strings.Contains(err.Error(), "MISSING ARGS") {
		t.Fatalf("biquad~ missing args err = %v", err)
	}
	// Arguments end at the first @attr (Max SDK attr_args_offset): words after it are attribute values.
	if err := validateAddObject("matrix~", []string{"2", "2", "@ramp", "10"}); err != nil {
		t.Fatalf("matrix~ 2 2 @ramp 10 should pass: %v", err)
	}
	if err := validateAddObject("matrix~", []string{"@ramp", "10", "2", "2"}); err == nil || !strings.Contains(err.Error(), "MISSING ARGS") {
		t.Fatalf("matrix~ @ramp 10 2 2 has no arguments, err = %v", err)
	}
	if err := validateAddObject("+", []string{"5"}); err == nil || !strings.Contains(err.Error(), "FLOAT REQUIRED") {
		t.Fatalf("+ int arg err = %v", err)
	}
	if err := validateAddObject("+", []string{"5."}); err != nil {
		t.Fatalf("+ float arg should pass: %v", err)
	}
	if err := validateAddObject("pack", []string{"i", "f", "s"}); err != nil {
		t.Fatalf("pack type specifiers should pass: %v", err)
	}
	if err := validateAddObject("coll", []string{"mydata"}); err == nil || !strings.Contains(err.Error(), "EMBED REQUIRED") {
		t.Fatalf("coll without @embed 1 err = %v", err)
	}
	if err := validateAddObject("coll", []string{"mydata", "@embed", "1"}); err != nil {
		t.Fatalf("coll with @embed 1 should pass: %v", err)
	}

	if w := preCreateWarnings("js", nil); !strings.Contains(w, "LEGACY") {
		t.Errorf("js warning = %q", w)
	}
	if w := preCreateWarnings("t", []string{"b", "i"}); !strings.Contains(w, "RTL") {
		t.Errorf("t warning = %q", w)
	}
	if w := postCreateWarnings("live.dial"); !strings.Contains(w, "_parameter_longname") {
		t.Errorf("live.dial post warning = %q", w)
	}
	if w := postCreateWarnings("cycle~"); w != "" {
		t.Errorf("cycle~ post warning = %q, want empty", w)
	}
}

func TestApplyDryRunUpdateClassChangeAndDiffSaved(t *testing.T) {
	// Dry-run with box_via: sba does not contact Max.
	f := newFakeMax()
	spec := writeTemp(t, "s.json", `{
		"patcher": "dry.maxpat",
		"box_via": "sba",
		"objects": [
			{"name": "osc", "text": "cycle~ 440", "pos": [10, 20], "box": {"presentation": 1}}
		]
	}`)
	out, err := runCLI(t, f, "apply", "--no-validate", "--dry-run", spec)
	if err != nil {
		t.Fatalf("apply --dry-run failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "sba osc presentation 1") || len(f.calls) != 0 {
		t.Fatalf("dry-run out=%q calls=%d", out, len(f.calls))
	}

	// DiffReadback with full=true reports extra objects and cords.
	parsed, err := ParseSpec([]byte(`{"patcher":"x.maxpat","objects":[{"name":"a","text":"cycle~ 440"}],"connections":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	rb := map[string]any{
		"boxes": []any{
			map[string]any{"box": map[string]any{"varname": "a", "maxclass": "newobj", "text": "cycle~ 440"}},
			map[string]any{"box": map[string]any{"varname": "extra_box", "maxclass": "newobj", "text": "print"}},
		},
		"lines": []any{
			map[string]any{"patchline": map[string]any{"source": []any{"a", 0}, "destination": []any{"extra_box", 0}}},
		},
	}
	diffs := DiffReadback(parsed, rb, true)
	if len(diffs) != 2 {
		t.Fatalf("full DiffReadback got %+v, want 2 EXTRA items", diffs)
	}

	// DiffSavedFile checks parameter_enum, parameter_mmax, default 0..127, and null box wildcard.
	savedSpec, err := ParseSpec([]byte(`{
		"patcher": "x.maxpat",
		"objects": [
			{"name": "d1", "text": "live.dial", "attrs": {"_parameter_range": [0, 100]}, "box": {"presentation_rect": [10, 20, null, 48]}},
			{"name": "m1", "text": "live.menu", "attrs": {"_parameter_range": ["Sine", "Saw"]}}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	pj := map[string]any{
		"patcher": map[string]any{
			"boxes": []any{
				map[string]any{"box": map[string]any{
					"varname":           "d1",
					"maxclass":          "live.dial",
					"presentation_rect": []any{10.0, 20.0, 44.0, 48.0},
					"saved_attribute_attributes": map[string]any{
						"valueof": map[string]any{"parameter_mmax": 100.0},
					},
				}},
				map[string]any{"box": map[string]any{
					"varname":  "m1",
					"maxclass": "live.menu",
					"saved_attribute_attributes": map[string]any{
						"valueof": map[string]any{"parameter_enum": []any{"Sine", "Saw"}},
					},
				}},
			},
		},
	}
	if dm := DiffSavedFile(savedSpec, pj); len(dm) != 0 {
		t.Fatalf("DiffSavedFile unexpected mismatches: %+v", dm)
	}
}

func TestAutoConsoleHostOnlyAndOwnedQuery(t *testing.T) {
	oldOwned := ownedQuery
	autoConsole.active = false
	autoConsole.off = false
	defer func() { ownedQuery = oldOwned; autoConsole.active = false; autoConsole.off = false }()

	// Host-only warning does not fail with exit 7.
	ownedQuery = func(int64) consoleOwnership { return consoleOwnership{} }
	out, err := runConsoleCheck(t, "add_object", map[string]any{"obj_type": "live.banks"},
		"[2026-12-01 10:00:00.000000 error] could not get parameter hub\n")
	if err != nil || !strings.Contains(out, "host-only") {
		t.Fatalf("hostOnlyRE: out=%q err=%v", out, err)
	}

	// Line caught only in another session's patcher warns instead of failing.
	ownedQuery = func(int64) consoleOwnership {
		return consoleOwnership{others: []string{"doesn't understand boom"}}
	}
	out, err = runConsoleCheck(t, "send_message_to_object", map[string]any{"varname": "osc", "message": "boom"},
		"[2026-12-01 10:00:00.000000 error] doesn't understand \"boom\"\n")
	if err != nil || !strings.Contains(out, "other session's patcher") {
		t.Fatalf("otherSession attribution: out=%q err=%v", out, err)
	}

	// Line caught in own patcher fails with exit 7 even if also in others.
	ownedQuery = func(int64) consoleOwnership {
		return consoleOwnership{own: []string{"doesn't understand boom"}, others: []string{"doesn't understand boom"}}
	}
	_, err = runConsoleCheck(t, "send_message_to_object", map[string]any{"varname": "osc", "message": "boom"},
		"[2026-12-01 10:00:00.000000 error] doesn't understand \"boom\"\n")
	var ec *exitCodeError
	if !errors.As(err, &ec) || ec.code != exitConsole {
		t.Fatalf("own session line should exit 7, got %v", err)
	}
}

func TestDBCommandsAndOfflineKnowledgeCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// F-1: with XDG_DATA_HOME or MAX9CLI_DB set by the caller, "db install" below replaced the caller's
	// real database with the fixture. Both are cleared so every path resolves under the temporary HOME.
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("MAX9CLI_DB", "")
	dbPath := seedCmdTestDB(t)
	f := newFakeMax()

	// db install -> db verify -> db status.
	out, err := runCLI(t, f, "db", "install", dbPath)
	if err != nil || !strings.Contains(out, "Installed:") {
		t.Fatalf("db install: out=%q err=%v", out, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "max9cli", "max_knowledge.db")); err != nil {
		t.Fatalf("db install must write under the temporary HOME: %v", err)
	}
	out, err = runCLI(t, f, "db", "verify")
	if err != nil || !strings.Contains(out, "Status: OK") {
		t.Fatalf("db verify: out=%q err=%v", out, err)
	}
	out, err = runCLI(t, f, "db", "status")
	if err != nil || !strings.Contains(out, "Objects") {
		t.Fatalf("db status: out=%q err=%v", out, err)
	}

	// Offline knowledge CLI commands against seeded DB.
	cases := [][]string{
		{"--db", dbPath, "doc", "cycle~"},
		{"--db", dbPath, "doc", "list", "--module", "msp"},
		{"--db", dbPath, "search", "cycle~"},
		{"--db", dbPath, "guide", "cycle~"},
		{"--db", dbPath, "guide", "--id", "1", "--type", "tutorial"},
		{"--db", dbPath, "jsapi", "list"},
		{"--db", dbPath, "jsapi", "Patcher"},
		{"--db", dbPath, "lom", "list"},
		{"--db", dbPath, "lom", "tree"},
		{"--db", dbPath, "lom", "Song"},
		{"--db", dbPath, "help", "cycle~"},
		{"--db", dbPath, "help", "search", "frequency"},
	}
	for _, argv := range cases {
		out, err := runCLI(t, f, argv...)
		if err != nil {
			t.Errorf("CLI %v failed: %v\nout=%s", argv, err, out)
		}
		if strings.TrimSpace(out) == "" {
			t.Errorf("CLI %v produced empty output", argv)
		}
	}
}

func TestTruthMultiObjectAndUserguideOnly(t *testing.T) {
	fakeInstall(t)
	f := newFakeMax()

	// Multi-object JSON output wraps results in an array.
	out, err := runCLI(t, f, "truth", "blip~", "need~", "-q", "outlet", "--json")
	if err != nil {
		t.Fatalf("truth multi-object --json failed: %v\n%s", err, out)
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) != 2 {
		t.Fatalf("expected JSON array of 2 truth results, err=%v out=%s", err, out)
	}

	// Question-only (no object) searches the userguide (seed enough sentences for realistic IDF).
	var filler strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&filler, `children: "Filler sentence number %d describes unrelated MIDI routing topics." `, i)
	}
	extra, _ := json.Marshal(map[string]any{"title": "Filler", "content": filler.String()})
	extraPath := filepath.Join(truthC74(), "docs", "userguide", "content", "filler.json")
	if err := os.WriteFile(extraPath, extra, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runCLI(t, f, "truth", "-q", "floating point 64-bit double precision blips")
	if err != nil {
		t.Fatalf("truth userguide-only failed: err=%v out=%s", err, out)
	}
	if !strings.Contains(out, "64-bit") {
		t.Fatalf("expected userguide hit in output:\n%s", out)
	}
}

func TestPatchAndBrokerCLICommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	f := newFakeMax("a", "b")

	// broker status when not running.
	out, err := runCLI(t, f, "broker", "status")
	if err != nil || !strings.Contains(out, "not running") {
		t.Fatalf("broker status: out=%q err=%v", out, err)
	}

	// batch helpers: ac, sab, cob, chain, am.
	batchCases := [][]string{
		{"ac", "cycle~", "10", "20", "440", "--varname", "osc1", "--attr", "fontsize=12"},
		{"sab", "a", "fontsize=12", "bgcolor=1 0 0 1"},
		{"cob", "a:0-b:0"},
		{"chain", "cycle~ 440", "dac~", "--x", "50", "--y", "50", "--spacing", "40", "--varnames", "c1,c2"},
		{"am", "--spec", "cycle~ 10 20 --varname m1", "--spec", "dac~ 10 80 --varname m2"},
	}
	for _, argv := range batchCases {
		if out, err := runCLI(t, f, argv...); err != nil {
			t.Errorf("CLI %v failed: %v\nout=%s", argv, err, out)
		}
	}

	// Connections, properties, cord-color, cord-shape, raw, session.
	f.override["set_cord_color"] = func(map[string]any) *transport.Response { return ok(map[string]any{"changed": 1}) }
	f.override["set_cord_shape"] = func(map[string]any) *transport.Response { return ok(map[string]any{"shaped": 1, "skipped": 0}) }
	otherCases := [][]string{
		{"co", "a", "0", "b", "0"},
		{"dc", "a", "0", "b", "0"},
		{"sa", "a", "fontsize", "12"},
		{"msg", "a", "440"},
		{"bang", "a"},
		{"cord-color", "a", "0", "b", "0", "1", "0", "0", "1"},
		{"cord-shape", "lineup", "a", "0", "b", "0"},
		{"raw", "health", "{}"},
		{"session", "show"},
	}
	for _, argv := range otherCases {
		if out, err := runCLI(t, f, argv...); err != nil {
			t.Errorf("CLI %v failed: %v\nout=%s", argv, err, out)
		}
	}
}

func TestVersionOfflineCharacterize(t *testing.T) {
	app := filepath.Join(t.TempDir(), "Max.app")
	_ = os.MkdirAll(filepath.Join(app, "Contents"), 0o755)
	_ = os.WriteFile(filepath.Join(app, "Contents", "Info.plist"),
		[]byte(`<plist><dict><key>CFBundleShortVersionString</key><string>9.2.1</string></dict></plist>`), 0o644)
	t.Setenv("MAX9CLI_MAX_APP", app)
	dbPath := seedCmdTestDB(t)

	f := newFakeMax()
	out, err := runCLI(t, f, "--db", dbPath, "version", "--offline", "--check")
	if err != nil {
		t.Fatalf("version --offline --check failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Database status: OK") {
		t.Fatalf("expected OK status, got:\n%s", out)
	}
	if len(f.calls) != 0 {
		t.Fatalf("version --offline contacted Max: %+v", f.calls)
	}

	// Ensure reportError prints usage only for usage-shaped errors.
	var buf bytes.Buffer
	reportError(&buf, versionCmd, errors.New("unknown flag: --nope"))
	if !strings.Contains(buf.String(), "Usage:") {
		t.Errorf("expected Usage line for unknown flag, got %q", buf.String())
	}
	buf.Reset()
	reportError(&buf, versionCmd, errors.New("connection refused"))
	if strings.Contains(buf.String(), "Usage:") {
		t.Errorf("unexpected Usage line for runtime error, got %q", buf.String())
	}
}

func TestWaitConsoleQuietReturnsAfterQuietPeriod(t *testing.T) {
	log := filepath.Join(t.TempDir(), "Max.log")
	_ = os.WriteFile(log, []byte("initial\n"), 0o600)
	oldQuiet, oldMax, oldPoll := consoleQuiet, consoleMax, consolePollEvery
	consoleQuiet = 20 * time.Millisecond
	consoleMax = 200 * time.Millisecond
	consolePollEvery = 5 * time.Millisecond
	defer func() { consoleQuiet, consoleMax, consolePollEvery = oldQuiet, oldMax, oldPoll }()

	start := time.Now()
	waitConsoleQuiet(log)
	if el := time.Since(start); el < 15*time.Millisecond || el >= 180*time.Millisecond {
		t.Fatalf("waitConsoleQuiet took %v, expected ~20ms", el)
	}
}
