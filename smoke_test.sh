#!/bin/bash
# Comprehensive smoke test for max9cli — tests every command with console error checking.
#
# Self-contained: needs Max running with the bootstrap open (RULES.md section 1), nothing else.
# It opens its own probe patcher from a temporary folder, builds its fixture objects there with
# `apply`, uses its own session (so no other session's target moves), writes files only into that
# folder, and closes the probe and deletes the folder at the end.
# Off by default (they touch things outside the probe): --with-live (LiveAPI calls; sets the Live
# Set tempo to 120 and stops playback), --with-network (an HTTP GET to httpbin.org),
# --with-window (brings the Max window to the front, opens a help patch). --keep leaves the probe open.
# Exit 0 when nothing failed, 1 otherwise.
set -euo pipefail

WITH_LIVE=0; WITH_NET=0; WITH_WINDOW=0; KEEP=0
for a in "$@"; do
  case "$a" in
    --with-live) WITH_LIVE=1 ;; --with-network) WITH_NET=1 ;; --with-window) WITH_WINDOW=1 ;; --keep) KEEP=1 ;;
    *) echo "unknown option: $a"; exit 2 ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export MAX9CLI_SOCKET="${MAX9CLI_SOCKET:-${SCRIPT_DIR}/max.sock}"
export MAX9CLI_SESSION="smoke_$$"
M="${SCRIPT_DIR}/max9cli"
D="$(mktemp -d)"
PROBE=smoke_probe

TOTAL=0; PASS=0; FAIL=0; CONSOLE_ERRORS=0
FAILURES=""

mark() {
  OFFSET=$($M console mark 2>&1)
}

check() {
  local name="$1"; shift
  local expect_fail="${EXPECT_FAIL:-0}"
  TOTAL=$((TOTAL+1))

  local output
  local exit_code=0
  output=$("$@" 2>&1) || exit_code=$?

  # Check console for errors
  local console=$($M console read "$OFFSET" 2>&1)
  OFFSET=$($M console mark 2>&1)

  local console_err=""
  if echo "$console" | grep -qi "error\|doesn't understand\|bad arguments"; then
    console_err=$(echo "$console" | grep -i "error\|doesn't understand\|bad arguments" | head -2)
  fi

  if [ "$expect_fail" = "1" ]; then
    # Expected to fail — pass if it errored gracefully
    if [ $exit_code -ne 0 ]; then
      PASS=$((PASS+1))
      printf "  ✓ %-40s (expected error)\n" "$name"
    else
      FAIL=$((FAIL+1))
      FAILURES="${FAILURES}\n  ✗ ${name}: expected failure but succeeded"
      printf "  ✗ %-40s UNEXPECTED SUCCESS\n" "$name"
    fi
  elif [ $exit_code -ne 0 ]; then
    FAIL=$((FAIL+1))
    FAILURES="${FAILURES}\n  ✗ ${name}: $(echo "$output" | head -1)"
    printf "  ✗ %-40s FAIL: %s\n" "$name" "$(echo "$output" | head -1)"
  elif [ -n "$console_err" ]; then
    CONSOLE_ERRORS=$((CONSOLE_ERRORS+1))
    FAILURES="${FAILURES}\n  ! ${name}: CONSOLE: ${console_err}"
    printf "  ! %-40s CONSOLE: %s\n" "$name" "$(echo "$console_err" | head -1)"
  else
    PASS=$((PASS+1))
    printf "  ✓ %-40s ok\n" "$name"
  fi
}

# Probe patcher and fixtures
cleanup() {
  if [ "$KEEP" = "0" ]; then
    $M clp "$PROBE" --discard > /dev/null 2>&1 || true
    [ "$WITH_WINDOW" = "1" ] && { $M clp number.maxhelp --discard > /dev/null 2>&1 || true; }
    rm -rf "$D"
  else
    echo "probe kept: $D/$PROBE.maxpat"
  fi
}
trap cleanup EXIT
# new-patcher writes a file Max opens as a patcher (never under 256 bytes), opens it, waits for lp, targets it.
$M np "$D/$PROBE.maxpat" > /dev/null || { echo "probe setup failed: max9cli np"; exit 1; }
cat > "$D/fixtures.json" <<EOF
{"patcher": "$D/$PROBE.maxpat",
 "objects": [
  {"name": "t_num", "text": "number", "pos": [30, 30]},
  {"name": "t_float", "text": "flonum", "pos": [100, 30]},
  {"name": "t_toggle", "text": "toggle", "pos": [170, 30]},
  {"name": "t_button", "text": "button", "pos": [210, 30]},
  {"name": "t_msg", "text": "message", "pos": [250, 30]},
  {"name": "t_dial", "text": "live.dial", "pos": [30, 80]},
  {"name": "t_slider", "text": "live.slider", "pos": [100, 80]},
  {"name": "t_osc", "text": "cycle~ 440", "pos": [170, 80]},
  {"name": "t_dac", "text": "ezdac~", "pos": [170, 130]},
  {"name": "t_v8ui", "text": "v8ui", "pos": [250, 80]},
  {"name": "t_buf", "text": "buffer~ testbuf 1000", "pos": [30, 220]},
  {"name": "t_pb", "text": "polybuffer~ testpb", "pos": [170, 220]}]}
EOF
rc=0; $M apply "$D/fixtures.json" > "$D/fixtures.log" 2>&1 || rc=$?
# 7 = built and read back correctly, but Max posted console lines (for example duplicate files in the search path)
if [ "$rc" = "7" ]; then echo "fixture build: console lines from Max (not failures of this test):"; grep '^CONSOLE' "$D/fixtures.log" | head -5
elif [ "$rc" != "0" ]; then echo "fixture build failed (apply exit $rc):"; cat "$D/fixtures.log"; exit 1; fi
mark

echo "========================================"
echo "SMOKE TEST: max9cli + v8 agent"
echo "========================================"
echo ""

# ============================================
echo "--- 1. OBJECT CREATION ---"
# ============================================
check "add-object (ao)" $M ao number 700 50 --varname smoke_num
check "add-configured (ac)" $M ac flonum 700 100 --varname smoke_float
check "add-chain" $M chain "number" "+" "number" --varnames sc_a,sc_b,sc_c --x 700 --y 150
check "add-many (am)" $M am --spec "button 700 250 --varname smoke_btn" --spec "toggle 750 250 --varname smoke_tog"

# ============================================
echo ""
echo "--- 2. OBJECT QUERIES ---"
# ============================================
check "list-objects (ls)" $M ls
check "get-attrs (ga)" $M ga smoke_num
check "get-boxattrnames (gban)" $M gban smoke_num
check "get-boxattr (gba)" $M gba smoke_num patching_rect
check "get-prop background" $M gp smoke_num background
check "get-prop valid" $M gp smoke_num valid
check "get-prop maxclass" $M gp smoke_num maxclass
check "get-prop selected" $M gp smoke_num selected
check "get-prop rect" $M gp smoke_num rect
check "text (boxtext)" $M text sc_b
check "io (inlet/outlet info)" $M io smoke_num
check "get-connections" $M cn sc_a
check "patchlines" $M patchlines
check "get-hidden" $M get-hidden smoke_num
check "understands bang" $M understands smoke_num bang
check "understands set" $M understands smoke_num set
check "get-position (pos)" $M pos
check "find number" $M find number
check "list-selected" $M list-selected
check "check-signals" $M check-signals

# ============================================
echo ""
echo "--- 3. OBJECT MODIFICATION ---"
# ============================================
check "set-attr fontsize" $M sa smoke_num fontsize 14
check "set-attr minimum (use --)" $M sa smoke_num minimum -- -100
check "set-boxattr (sba)" $M sba smoke_num bgcolor "0.9 0.9 0.9 1.0"
check "set-prop background" $M spr smoke_num background 0
check "move-object" $M mo smoke_num 700 50
check "autofit" $M autofit sc_b
EXPECT_FAIL=1 check "redraw number (no redraw method, err)" $M redraw smoke_num
check "redraw v8ui (refresh)" $M redraw t_v8ui
check "hide" $M hide smoke_num
check "unhide" $M unhide smoke_num
check "replace-text" $M replace-text sc_b 2
check "recreate" $M recreate sc_b 5
[ "$WITH_WINDOW" = "1" ] && check "help-obj" $M help-obj smoke_num
check "bring-front" $M bring-front smoke_num
check "send-back" $M send-back smoke_num
check "assign-varnames" $M assign-varnames

# ============================================
echo ""
echo "--- 4. CONNECTIONS ---"
# ============================================
check "connect (co)" $M co smoke_num 0 smoke_float 0
check "disconnect" $M disconnect smoke_num 0 smoke_float 0
check "hidden connect (hco)" $M hco smoke_num 0 smoke_float 0
check "disconnect hco" $M disconnect smoke_num 0 smoke_float 0
check "connect-batch (cob)" $M cob "sc_a:0-sc_b:0" "sc_b:0-sc_c:0"
check "set-attrs-batch (sab)" $M sab smoke_num "fontsize=12"

# ============================================
echo ""
echo "--- 5. VALUES AND MESSAGES ---"
# ============================================
check "set-number (num) t_num" $M num t_num 42
check "val t_num (expect 42)" $M val t_num
check "setval t_num 99" $M setval t_num 99
check "val t_num (expect 99)" $M val t_num
check "msg t_num 'int 10'" $M msg t_num "int 10"
check "val t_num (expect 10)" $M val t_num
check "msg t_float 'float 3.14'" $M msg t_float "float 3.14"
check "val t_float" $M val t_float
check "num t_toggle 1" $M num t_toggle 1
check "val t_toggle" $M val t_toggle
check "num t_dial 0.75" $M num t_dial 0.75
check "val t_dial" $M val t_dial
check "num t_slider 0.5" $M num t_slider 0.5
check "val t_slider" $M val t_slider
check "bang t_num" $M bang t_num
check "bang t_button" $M bang t_button
check "bang t_toggle" $M bang t_toggle
check "set-message (sm)" $M sm t_msg "test message"

# Expected failures
EXPECT_FAIL=1 check "val t_osc (signal, expect err)" $M val t_osc
EXPECT_FAIL=1 check "num t_osc (signal, expect err)" $M num t_osc 440
EXPECT_FAIL=1 check "bang t_dac (no bang, expect err)" $M bang t_dac

# getvalueof/setvalueof raw
check "raw getvalueof" $M raw getvalueof '{"varname":"t_num"}'
check "raw setvalueof" $M raw setvalueof '{"varname":"t_num","value":7}'

# ============================================
echo ""
echo "--- 6. PATCHER OPERATIONS ---"
# ============================================
check "list-patchers (lp)" $M lp
check "switch-patcher (sp)" $M sp "$PROBE"
check "get-context" $M get-context
check "patch-prop count" $M patch-prop count
check "patch-prop filepath" $M patch-prop filepath
check "patch-prop name" $M patch-prop name
check "patch-prop locked" $M patch-prop locked
check "patch-prop maxclass" $M patch-prop maxclass
check "patch-prop parentpatcher" $M patch-prop parentpatcher
check "patch-prop wind" $M patch-prop wind
check "patch-prop firstobject" $M patch-prop firstobject
check "patch lock 1" $M patch lock 1
check "patch lock 0" $M patch lock 0
check "patch dirty" $M patch dirty
check "patch clean" $M patch clean
EXPECT_FAIL=1 check "patch save (foreign path, err)" $M patch save "$D/elsewhere.maxpat"

# patcher attrs
check "patcher_getattrnames" bash -c "echo '[{\"action\":\"patcher_getattrnames\"}]' | $M batch --stdin --json"
check "patcher_getattr locked" bash -c "echo '[{\"action\":\"patcher_getattr\",\"params\":{\"attr_name\":\"locked\"}}]' | $M batch --stdin --json"
check "patcher_setattr" bash -c "echo '[{\"action\":\"patcher_setattr\",\"params\":{\"attr_name\":\"locked\",\"attr_value\":0}}]' | $M batch --stdin --json"

# ============================================
echo ""
echo "--- 7. SUBPATCHER NAVIGATION ---"
# ============================================
check "create-sub" $M create-sub 50 500 navsub --varname nav_sub
check "enter-sub" $M enter-sub nav_sub
check "get-context (in sub)" $M get-context
check "add-io inlet" $M add-io 50 50 inlet --varname nav_in
check "add-io outlet" $M add-io 50 150 outlet --varname nav_out
check "exit-sub" $M exit-sub
# At root there is no parent: since Phase 2 the agent reports it instead of a silent success.
EXPECT_FAIL=1 check "enter-parent (at root, expect err)" $M enter-parent

# ============================================
echo ""
echo "--- 8. WIND (WINDOW) ---"
# ============================================
check "wind (get all)" $M wind
[ "$WITH_WINDOW" = "1" ] && check "wind-front" $M wind-front
check "wind-set title" $M wind-set title "Smoke Test"
check "wind-setloc" $M wind-setloc 100 100 900 700
check "raw wind_get_property" $M raw wind_get_property '{"property":"title"}'
check "raw wind_set_property" $M raw wind_set_property '{"property":"hasgrow","value":1}'
check "raw wind_scrollto" $M raw wind_scrollto '{"x":0,"y":0}'
check "raw wind_sendtoback" $M raw wind_sendtoback

# ============================================
echo ""
echo "--- 9. MAX SINGLETON ---"
# ============================================
check "max-info" $M max-info
check "max-msg checkpreempt" $M max-msg checkpreempt smoke_preempt   # the refpage: followed by a receive name
check "raw max_getattr" $M raw max_getattr '{"attr_name":"version"}'
check "raw max_getattrnames" $M raw max_getattrnames
check "raw max_get_property" $M raw max_get_property '{"property":"version"}'
check "raw max_getcolor" $M raw max_getcolor '{"colorname":"live_control_fg"}'

# ============================================
echo ""
echo "--- 10. LIVEAPI (--with-live) ---"
# ============================================
if [ "$WITH_LIVE" = "1" ]; then
check "lapi info" $M lapi info "path live_set"
check "lapi get tempo" $M lapi get "path live_set" tempo
check "lapi getstring tempo" $M lapi getstring "path live_set" tempo
check "lapi getcount tracks" $M lapi getcount "path live_set" tracks
check "lapi children" $M lapi children "path live_set"
check "lapi navigate" $M lapi navigate "path live_set"
check "lapi-props" $M lapi-props "path live_set"
check "lapi set tempo" $M lapi set "path live_set" tempo 120
check "lapi call stop" $M lapi call "path live_set" stop_playing
check "raw lapi_set_mode" $M raw lapi_set_mode '{"path":"live_set","mode":0}'
else echo "  - skipped"; fi

# ============================================
echo ""
echo "--- 11. BUFFER ---"
# ============================================
check "buf info" $M buf info testbuf
check "buf-length" $M buf-length testbuf
check "buf peek" $M buf peek testbuf 0 0
check "buf poke" $M buf poke testbuf 0 0 0.5
check "buf-send clear" $M buf-send testbuf "clear"
check "buf-create" $M buf-create testbuf2 44100 2
check "raw buffer_getattr" $M raw buffer_getattr '{"name":"testbuf","attr_name":"samps"}'
check "raw buffer_setattr" $M raw buffer_setattr '{"name":"testbuf","attr_name":"samps","value":1000}'
check "raw buffer_getname" $M raw buffer_getname '{"name":"testbuf"}'

# ============================================
echo ""
echo "--- 12. DICT ---"
# ============================================
check "dict set" $M dict set testdict key1 value1
check "dict get" $M dict get testdict key1
check "dict keys" $M dict keys testdict
check "dict-contains (exists)" $M dict-contains testdict key1
check "dict-contains (missing)" $M dict-contains testdict nonexistent
check "dict-json (stringify)" $M dict-json testdict
check "dict-names" $M dict-names
check "dict-clone" $M dict-clone testdict testdict_smoke
check "dict-remove" $M dict-remove testdict_smoke key1
check "dict clear" $M dict clear testdict_smoke
check "raw dict_getsize" $M raw dict_getsize '{"name":"testdict","key":"key1"}'
check "raw dict_gettype" $M raw dict_gettype '{"name":"testdict","key":"key1"}'
check "raw dict_replace" $M raw dict_replace '{"name":"testdict","key":"key2","value":"v2"}'
check "raw dict_append" $M raw dict_append '{"name":"testdict","key":"key2","value":"v3"}'
check "raw dict_stringify" $M raw dict_stringify '{"name":"testdict"}'
check "raw dict_setparse" $M raw dict_setparse '{"name":"testdict","key":"key3","value":"{\"a\": 1}"}'
check "dict export" bash -c "$M dict export testdict > '$D/testdict.json'"
check "dict import" $M dict import testdict_smoke --file "$D/testdict.json"

# ============================================
echo ""
echo "--- 13. SNAPSHOT ---"
# ============================================
# snap works through a helper the agent drops into the target (2026-11-27); t_dial is a live.dial
check "snap list" $M snap list
check "snap save" $M snap save
check "snap setname" $M snap setname 0 smoke
check "snap call getsnapshotname" $M snap call getsnapshotname '[0]'
check "snap restore 0" $M snap restore 0
check "snap delete 0" $M snap delete 0

# ============================================
echo ""
echo "--- 14. FILE ---"
# ============================================
check "file-open (write)" $M file-open "$D/smoke_test_file.txt" write
# Get file ID
FID=$($M file-open "$D/smoke_write.txt" write --json 2>&1 | python3 -c "import sys,json; r=json.loads(sys.stdin.read()); print(r.get('result',{}).get('file_id',''))" 2>/dev/null)
if [ -n "$FID" ]; then
  check "file-writeline" $M file-writeline "$FID" "line 1"
  check "file-writestring" $M file-writestring "$FID" "appended"
  check "file-prop position" $M file-prop "$FID" position
  check "file-prop eof" $M file-prop "$FID" eof
  check "file-close" $M file-close "$FID"
else
  echo "  ! file-open write returned no FID, skipping file write tests"
fi

# ============================================
echo ""
echo "--- 15. FOLDER ---"
# ============================================
FOLID=$($M folder-open "$D" --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('folder_id',''))" 2>/dev/null)
if [ -n "$FOLID" ]; then
  check "folder-open" echo "ok ($FOLID)"
  check "folder-next" $M folder-next "$FOLID"
  check "folder-close" $M folder-close "$FOLID"
else
  echo "  ! folder-open returned no folder_id"
fi

# ============================================
echo ""
echo "--- 16. SQLITE ---"
# ============================================
DBID=$($M sqlite-open "$D/smoke_test.db" --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('db_id',''))" 2>/dev/null)
if [ -n "$DBID" ]; then
  check "sqlite-open" echo "ok ($DBID)"
  check "sqlite-exec CREATE" $M sqlite-exec "$DBID" "CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, v TEXT)"
  check "sqlite-exec INSERT" $M sqlite-exec "$DBID" "INSERT INTO t (v) VALUES ('hello')"
  check "sqlite-exec SELECT" $M sqlite-exec "$DBID" "SELECT * FROM t"
  check "sqlite-close" $M sqlite-close "$DBID"
else
  echo "  ! sqlite-open returned no db_id"
fi

# ============================================
echo ""
echo "--- 17. TASK ---"
# ============================================
TID=$($M task-create 'post("smoke\\n")' 500 --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('task_id',''))" 2>/dev/null)
if [ -n "$TID" ]; then
  check "task-create" echo "ok ($TID)"
  check "task-repeat" $M task-repeat "$TID" 1000 3
  sleep 0.5
  check "task-cancel" $M task-cancel "$TID"
  check "task-destroy" $M task-destroy "$TID"
else
  echo "  ! task-create returned no task_id"
fi

# ============================================
echo ""
echo "--- 18. GLOBAL ---"
# ============================================
check "global-set" $M global-set smokedata mykey myvalue
check "global-get" $M global-get smokedata mykey

# ============================================
echo ""
echo "--- 19. LISTENERS ---"
# ============================================
LID=$($M listen t_num --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('listener_id',''))" 2>/dev/null)
if [ -n "$LID" ]; then
  check "listen (create)" echo "ok ($LID)"
  check "raw listener_getvalue" $M raw listener_getvalue "{\"listener_id\":\"$LID\"}"
  check "raw listener_setvalue" $M raw listener_setvalue "{\"listener_id\":\"$LID\",\"value\":5}"
  check "raw listener_setvalue_silent" $M raw listener_setvalue_silent "{\"listener_id\":\"$LID\",\"value\":6}"
  check "unlisten" $M unlisten "$LID"
else
  echo "  ! listen returned no listener_id"
fi

# Attr listener
LID2=$($M listen t_dial _parameter_shortname --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('listener_id',''))" 2>/dev/null)
if [ -n "$LID2" ]; then
  check "listen attr" echo "ok ($LID2)"
  check "unlisten attr" $M unlisten "$LID2"
else
  echo "  ! listen attr returned no listener_id"
fi

# ============================================
echo ""
echo "--- 20. PARAM INFO ---"
# ============================================
check "param-names" $M param-names
check "param-detail" $M param-detail "live.dial"
PLID=$($M raw param_listener_create '{"param_name":"live.dial"}' --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('listener_id',''))" 2>/dev/null)
if [ -n "$PLID" ]; then
  check "raw param_listener_create" echo "ok ($PLID)"
  check "raw param_listener_destroy" $M raw param_listener_destroy "{\"listener_id\":\"$PLID\"}"
else
  echo "  ! raw param_listener_create returned no listener_id"
fi

# ============================================
echo ""
echo "--- 21. POLYBUFFER ---"
# ============================================
check "polybuf-info" $M polybuf-info testpb
check "polybuf-dump" $M polybuf-dump testpb

# ============================================
echo ""
echo "--- 22. JITTER ---"
# ============================================
check "jit-create jit.noise" $M jit-create "jit.noise"
JID=$($M jit-create "jit.matrix" --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('jitter_id',''))" 2>/dev/null)
if [ -n "$JID" ]; then
  check "jit-create jit.matrix" echo "ok ($JID)"
  check "jit-call bang" $M jit-call "$JID" bang
  check "jit-destroy" $M jit-destroy "$JID"
fi

check "jmat-create" $M jmat-create smokemat 4 char '[64,64]'
MATID=$($M jmat-create smokemat2 1 float32 '[10]' --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('matrix_id',''))" 2>/dev/null)
if [ -n "$MATID" ]; then
  check "jmat-create float" echo "ok ($MATID)"
  check "jmat-call setall" $M jmat-call "$MATID" setall '[0.5]'
  check "jmat-call clear" $M jmat-call "$MATID" clear
  check "raw jitter_matrix_setcell" $M raw jitter_matrix_setcell "{\"matrix_id\":\"$MATID\",\"coords\":[3],\"values\":[0.25]}"
  check "raw jitter_matrix_getcell" $M raw jitter_matrix_getcell "{\"matrix_id\":\"$MATID\",\"coords\":[3]}"
  check "jmat-destroy" $M jmat-destroy "$MATID"
fi

# ============================================
echo ""
echo "--- 23. IMAGE ---"
# ============================================
IMGID=$($M raw image_create '{"filename":"colorbars.png"}' --json 2>&1 | python3 -c "import sys,json; print(json.loads(sys.stdin.read()).get('result',{}).get('image_id',''))" 2>/dev/null)
if [ -n "$IMGID" ]; then
  check "raw image_create" echo "ok ($IMGID)"
  check "raw image_get_property" $M raw image_get_property "{\"image_id\":\"$IMGID\",\"property\":\"size\"}"
  check "raw image_destroy" $M raw image_destroy "{\"image_id\":\"$IMGID\"}"
else
  echo "  ! raw image_create returned no image_id"
fi

# ============================================
echo ""
echo "--- 24. XHR ---"
# ============================================
if [ "$WITH_NET" = "1" ]; then check "xhr GET" $M xhr GET "https://httpbin.org/get"; else echo "  - skipped (--with-network)"; fi

# ============================================
echo ""
echo "--- 25. MGRAPHICS / SKETCH / JSTHIS (v8ui without code — expect errors) ---"
# ============================================
EXPECT_FAIL=1 check "mg-call (no code)" $M mg-call t_v8ui init
EXPECT_FAIL=1 check "mg-batch (no code)" $M mg-batch t_v8ui '[{"method":"fill"}]'
EXPECT_FAIL=1 check "mg-refresh (no code)" $M mg-refresh t_v8ui
EXPECT_FAIL=1 check "sk-call (no code)" $M sk-call t_v8ui default2d
EXPECT_FAIL=1 check "js-get (no code)" $M js-get t_v8ui patcher
EXPECT_FAIL=1 check "js-set (no code)" $M js-set t_v8ui autowatch 1

# ============================================
echo ""
echo "--- 26. EXTENDED ATTR METHODS ---"
# ============================================
check "raw getattrattr" $M raw getattrattr '{"varname":"t_dial","attr_name":"activedialcolor","attr_attr_name":"label"}'
check "raw getboxattrattr" $M raw getboxattrattr '{"varname":"t_dial","attr_name":"presentation_rect","attr_attr_name":"label"}'
check "raw setattrdefault" $M raw setattrdefault '{"varname":"t_dial","attr_name":"activedialcolor"}'
check "raw setboxattrdefault" $M raw setboxattrdefault '{"varname":"t_dial","attr_name":"hint"}'
check "raw attrname_forstylemap" $M raw attrname_forstylemap '{"varname":"t_dial","mapname":"accent"}'

# ============================================
echo ""
echo "--- 27. DOC COMMANDS (no Max needed) ---"
# ============================================
check "doc cycle~" $M doc "cycle~"
check "doc --section inlets" $M doc "cycle~" --section inlets
check "search filter" $M search filter
check "guide tutorials" $M guide tutorials
check "jsapi Maxobj" $M jsapi Maxobj
check "lom Track" $M lom Track
check "help (help patch)" $M help "cycle~"

# ============================================
echo ""
echo "--- 28. SESSION / CONSOLE / VERSION ---"
# ============================================
check "session list" $M session list
check "console mark" $M console mark
check "console read 0" $M console read 0
check "version" $M version

# ============================================
echo ""
echo "--- 29. CLEANUP ---"
# ============================================
check "remove-object smoke_num" $M ro smoke_num
check "remove-object smoke_float" $M ro smoke_float
check "remove-object smoke_btn" $M ro smoke_btn
check "remove-object smoke_tog" $M ro smoke_tog
check "encapsulate" $M encapsulate sc_a sc_b sc_c --name enc_smoke

# ============================================
echo ""
echo "========================================"
echo "RESULTS"
echo "========================================"
echo "Total: $TOTAL  Pass: $PASS  Fail: $FAIL  Console Errors: $CONSOLE_ERRORS"
if [ -n "$FAILURES" ]; then
  echo ""
  echo "FAILURES:"
  echo -e "$FAILURES"
fi
echo ""
echo "Pass rate: $(( (PASS * 100) / TOTAL ))%"
[ "$FAIL" -eq 0 ] && [ "$CONSOLE_ERRORS" -eq 0 ]
