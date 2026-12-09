#!/usr/bin/env python3
"""Embed agent/dispatcher.js into the v8.codebox of agent/max-agent.maxpat, or check that they match.

Max runs the code embedded in max-agent.maxpat, not dispatcher.js: an edit to dispatcher.js does nothing until it
is embedded (they were out of sync for 169 days in 2026).
The Go test agent_embed_test.go fails while they differ.

  python3 embed_dispatcher.py --check    exit 1 when the embedded code differs from dispatcher.js (read-only)
  python3 embed_dispatcher.py --write    replace the one "code" literal in the maxpat (rest of the file untouched)
Then reload the agent: open -g bootstrap.maxpat again after closing it, or restart Max (rules/setup-recovery.md).
"""
import argparse
import hashlib
import json
import os
import re
import sys
import tempfile
from pathlib import Path

ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
ap.add_argument("--agent-dir", default=str(Path(__file__).resolve().parent))
g = ap.add_mutually_exclusive_group(required=True)
g.add_argument("--check", action="store_true")
g.add_argument("--write", action="store_true")
a = ap.parse_args()

d = Path(a.agent_dir)
mp_path = d / "max-agent.maxpat"
raw = mp_path.read_text(encoding="utf-8")
js_path = d / "dispatcher.js"
# Read bytes: read_text() turns CRLF into LF, but `max9cli version` (cmd/agentversion.go) hashes the raw bytes and
# finds no hash line in a CRLF file. A CRLF file is rewritten with LF so both sides hash the same bytes.
js_disk = js_path.read_bytes().decode("utf-8")
js = js_disk.replace("\r\n", "\n")

# AGENT_CODE_HASH: sha256 of dispatcher.js with the hash value blank, first 12 hex digits. `max9cli version`
# computes the same from the file on disk and compares it with what the running agent reports.
HASH_RE = re.compile(r'^(const AGENT_CODE_HASH = ")([0-9a-f]*)(";)$', re.M)
hm = HASH_RE.search(js)
if not hm:
    sys.exit("dispatcher.js has no AGENT_CODE_HASH line")
want = hashlib.sha256(HASH_RE.sub(r"\g<1>\g<3>", js, count=1).encode("utf-8")).hexdigest()[:12]
if hm.group(2) != want:
    if a.check:
        print(f"AGENT_CODE_HASH is stale ({hm.group(2) or 'empty'}, want {want}): run --write")
        sys.exit(1)
    js = HASH_RE.sub(r"\g<1>" + want + r"\g<3>", js, count=1)
if js != js_disk and a.check:
    print("dispatcher.js has CRLF line endings: run --write")
    sys.exit(1)


def write_atomic(path, text):
    # Temp file in the same folder, then rename: an interrupted write never leaves half a file.
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix="." + path.name + ".")
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="") as f:
            f.write(text)
        os.chmod(tmp, path.stat().st_mode & 0o777)
        os.replace(tmp, path)
    except BaseException:
        os.unlink(tmp)
        raise


boxes = []


def walk(p):
    for b in p.get("boxes", []):
        bx = b["box"]
        if bx.get("maxclass") == "v8.codebox" and isinstance(bx.get("code"), str):
            boxes.append(bx)
        if "patcher" in bx:
            walk(bx["patcher"])


walk(json.loads(raw)["patcher"])
if len(boxes) != 1:
    sys.exit(f"expected exactly one v8.codebox with code, found {len(boxes)}")
emb = boxes[0]["code"].replace("\r\n", "\n")
same = emb == js
print(f"embedded == dispatcher.js: {same} (embedded {len(emb)} chars, dispatcher {len(js)} chars)")
if a.check:
    sys.exit(0 if same else 1)
# Validate everything before writing anything: dispatcher.js used to be rewritten before the maxpat checks ran.
new = None
if not same:
    pat = re.compile(r'("code"\s*:\s*)("(?:[^"\\]|\\.)*")')
    ms = list(pat.finditer(raw))
    if len(ms) != 1:
        sys.exit(f'expected one "code" literal, found {len(ms)}')
    m = ms[0]
    new = raw[:m.start(2)] + json.dumps(js, ensure_ascii=False) + raw[m.end(2):]
    json.loads(new)  # still valid JSON
if js != js_disk:
    write_atomic(js_path, js)
    print(f"AGENT_CODE_HASH = {want}")
if new is None:
    print("nothing to write")
    sys.exit(0)
write_atomic(mp_path, new)
print("written")
