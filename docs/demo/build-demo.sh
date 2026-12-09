#!/usr/bin/env bash
# The demo build: a small oscillator patch assembled one command at a time, paced so a screen recording
# of the patcher window reads well. record-demo.sh runs this against a fresh, empty patcher that is
# already the session's target. To run it alone, open one first with `max9cli np <path>.maxpat`.
#
# Usage: build-demo.sh <max9cli binary> <step log>
#   The step log gets one line per step: "<epoch seconds>\t<caption>", then a last line with an
#   empty caption that marks the end.
set -euo pipefail

M=${1:?max9cli binary}
LOG=${2:?step log}
PAUSE=${PAUSE:-1.1}

: > "$LOG"

# step <max9cli arguments...>: log the command as the caption with its time, run it, wait.
step() {
  local caption="max9cli" a
  for a in "$@"; do
    if [[ $a == *[' ']* ]]; then caption+=" \"$a\""; else caption+=" $a"; fi
  done
  python3 -c 'import sys, time; print("%.3f\t%s" % (time.time(), sys.argv[1]))' "$caption" >> "$LOG"
  "$M" "$@" > /dev/null
  sleep "$PAUSE"
}

sleep 1
step ao comment 30 12 "max9cli demo"
step ao flonum 30 48 --varname Freq
step ao "cycle~" 30 84 220 --varname Osc
step ao "*~" 30 120 0.2 --varname Gain
step ao "ezdac~" 30 160 --varname Out
step co Freq 0 Osc 0
step co Osc 0 Gain 0
step co Gain 0 Out 0
step co Gain 0 Out 1
step ao live.dial 130 55 --varname Level
step sa Level _parameter_range 0 1
step co Level 0 Gain 1
step setval Level 0.6
step msg Freq 330
step patch save

sleep 1.5
python3 -c 'import time; print("%.3f\t" % time.time())' >> "$LOG"
