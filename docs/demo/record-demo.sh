#!/usr/bin/env bash
# Records the demo: opens a fresh patcher in Max, films that one window while build-demo.sh assembles
# the patch, and turns the film into build-patch.gif with the commands as captions.
#
# Needs Max running with the agent (bootstrap.maxpat open), ffmpeg, and Swift (Xcode command line tools).
# Only the patcher window is filmed (screencapture -l <window id>), so nothing else on the screen can
# appear, and Max stays in the background. Captions are the script's own text. The patch lives in a
# temporary folder that is deleted at the end.
#
# Usage: docs/demo/record-demo.sh [output.gif]      (run from anywhere)
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
M=${MAX9CLI:-$ROOT/max9cli}
OUT=${1:-$HERE/build-patch.gif}
WORK=$(mktemp -d)
REC_PID=
FILM_SECONDS=40

cleanup() {
  [[ -n $REC_PID ]] && kill -INT "$REC_PID" 2>/dev/null || true
  "$M" clp oscillator --discard > /dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

"$M" health > /dev/null || { echo "no agent: open agent/bootstrap.maxpat first (RULES.md section 1)" >&2; exit 1; }

"$M" np "$WORK/oscillator.maxpat" > /dev/null
"$M" wind-setloc 100 100 400 400 > /dev/null

sleep 1

read -r WID WIN_W WIN_H < <(osascript -l JavaScript -e '
ObjC.import("CoreGraphics");
const list = ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1, 0)));
const w = list.find(x => x.kCGWindowOwnerName === "Max" && x.kCGWindowName === "oscillator");
w ? w.kCGWindowNumber + " " + w.kCGWindowBounds.Width + " " + w.kCGWindowBounds.Height : "";
')
[[ -n $WID ]] || { echo "patcher window not found" >&2; exit 1; }

# screencapture writes the file only when its time is up (stopping it early loses nothing but the end, but the
# film has no timestamps), so the end of the film is the moment this process exits: make-gif.py counts back.
screencapture -x -V "$FILM_SECONDS" -l "$WID" "$WORK/raw.mov" &
REC_PID=$!
sleep 1

"$HERE/build-demo.sh" "$M" "$WORK/steps.tsv"

wait "$REC_PID"; REC_PID=
REC_END=$(python3 -c 'import time; print(time.time())')
python3 "$HERE/make-gif.py" "$WORK/raw.mov" "$WORK/steps.tsv" "$REC_END" "$OUT" "$HERE/captions.swift" "$WIN_W" "$WIN_H"

# Metadata check: the file must not carry this user's name, home folder or machine name.
for s in "$USER" "$HOME" "$(hostname -s)"; do
  if grep -a -q -F -- "$s" "$OUT"; then echo "personal string '$s' found in $OUT" >&2; exit 1; fi
done
echo "wrote $OUT ($(du -k "$OUT" | cut -f1) KB); look through the frames before publishing"
