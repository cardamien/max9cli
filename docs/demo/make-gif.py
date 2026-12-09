#!/usr/bin/env python3
"""Turn a recording of the patcher window and the step log into a GIF with command captions.

Usage: make-gif.py <raw.mov> <steps.tsv> <out.gif> <captions.swift> <window width pt> <window height pt>
Crops the window's toolbars (title bar included), scales to 720 px wide, adds a caption bar underneath,
shows each caption from its step until the next one. Standard library only; needs ffmpeg and swift.
"""
import subprocess
import sys
import tempfile
from pathlib import Path

WIDTH, BAR, FPS = 640, 44, 12
# What screencapture -l films around a Max patcher window, in points: a shadow margin (56 left and right, 38 above,
# 75 below), then toolbars (41 left and right, 69 on top including the title bar, 76 below).
# The patch canvas is what is left. Measured on Max 9.2.1, macOS 27.
MARGIN_X, MARGIN_TOP, MARGIN_BOTTOM = 56, 38, 75
BAR_X, BAR_TOP, BAR_BOTTOM = 41, 69, 76


def main() -> None:
    raw, steps_file, rec_end, out, swift, win_w, win_h = sys.argv[1], sys.argv[2], float(sys.argv[3]), sys.argv[4], sys.argv[5], float(sys.argv[6]), float(sys.argv[7])
    steps = []
    for line in Path(steps_file).read_text().splitlines():
        t, _, caption = line.partition("\t")
        steps.append((float(t), caption))
    film = float(subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", raw],
                                capture_output=True, text=True, check=True).stdout)
    shift = film - rec_end  # film time = epoch + shift
    start = max(steps[0][0] + shift - 0.8, 0)  # keep 0.8 s of the empty patcher, drop the lead-in
    steps = [(t + shift - start, c) for t, c in steps]
    end = steps[-1][0]
    shown = [(t, steps[i + 1][0], c) for i, (t, c) in enumerate(steps[:-1]) if c]

    probe = subprocess.run(["ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height",
                            "-of", "csv=p=0", raw], capture_output=True, text=True, check=True).stdout.strip()
    w, _ = (int(v) for v in probe.split(","))
    k = w / (win_w + 2 * MARGIN_X)  # pixels per point in the film
    ix, it = round((MARGIN_X + BAR_X) * k), round((MARGIN_TOP + BAR_TOP) * k)
    crop_w = round((win_w - 2 * BAR_X) * k)
    crop_h = round((win_h - BAR_TOP - BAR_BOTTOM) * k)
    height = round(crop_h * WIDTH / crop_w / 2) * 2

    with tempfile.TemporaryDirectory() as tmp:
        tsv = Path(tmp, "captions.tsv")
        tsv.write_text("\n".join(f"{t}\t{c}" for t, _, c in shown))
        subprocess.run(["swift", swift, str(tsv), tmp, str(WIDTH), str(BAR)], check=True, stdout=subprocess.DEVNULL)
        cmd = ["ffmpeg", "-v", "error", "-y", "-ss", f"{start:.2f}", "-t", f"{end:.2f}", "-i", raw]
        for i in range(len(shown)):
            cmd += ["-loop", "1", "-i", f"{tmp}/cap-{i}.png"]
        chain = [f"[0:v]fps={FPS},crop={crop_w}:{crop_h}:{ix}:{it},scale={WIDTH}:{height},"
                 f"pad={WIDTH}:{height + BAR}:0:0:color=0x0e1316[v0]"]
        for i, (a, b, _) in enumerate(shown):
            chain.append(f"[v{i}][{i + 1}:v]overlay=0:{height}:enable='between(t,{max(a, 0):.2f},{b:.2f})'"
                         f":shortest=1[v{i + 1}]")
        chain.append(f"[v{len(shown)}]split[a][b];[a]palettegen=max_colors=96:stats_mode=diff[p];"
                     f"[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle")
        cmd += ["-filter_complex", ";".join(chain), "-map_metadata", "-1", "-loop", "0", out]
        subprocess.run(cmd, check=True)


if __name__ == "__main__":
    main()
