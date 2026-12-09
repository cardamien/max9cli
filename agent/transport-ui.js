// v8-target: max-9.2
// max9cli transport: the agent's socket server, start and stop, in the cardamien look (2026-11-27).
// Box 120 x 55 pt (max-agent.maxpat obj-14). Palette and roles: panel ground, structure for what is off,
// turquoise for agents, vermilion when something needs you, cream for names and the mark, names at 50 %.
// No frames, no boxes: flat colour plus opacity.
// The CD mark (cardamien) sits top left at the margin; on hover it plays a Wave through its dots.
// Type: Ableton Sans Light, which ships inside Max, so the face never depends on an installed font.
// In: running 0|1 (or an int) from max9cli.server. Out: script start | script stop.
autowatch = 1;
inlets = 1;
outlets = 1;

mgraphics.init();
mgraphics.relative_coords = 0;
mgraphics.autofill = 0;

const C = {
	panel: [0x0e / 255, 0x13 / 255, 0x16 / 255],
	structure: [0x50 / 255, 0x56 / 255, 0x57 / 255],
	grey: [0x92 / 255, 0x8f / 255, 0x7c / 255],
	cream: [0xfe / 255, 0xf5 / 255, 0xcf / 255],
	vermilion: [0xfc / 255, 0x94 / 255, 0x83 / 255],
	turquoise: [0x7c / 255, 0xd4 / 255, 0xd6 / 255],
};
const M = 7;                                                    // margin, pt
const LOGO = { x: M + 1.05, y: M + 1.05, pitch: 3.2, r: 1.05, cols: [4, 5, 4] };
const isD = (k, r) => (k === 1 && r >= 1 && r <= 3) || (k === 2 && (r === 1 || r === 2));
const HEADER = 24;                                              // y below which the controls start

let running = 0;
let zone = -1;                                                  // -1 none, 0 play, 1 stop, 2 mark
const hov = [0, 0];                                             // hover easing for play, stop (0..1)
const lg = { amp: 0, last: 0 };
let lastTick = 0;
const tick = new Task(frame);
tick.interval = 33;

function rgba(c, a) { mgraphics.set_source_rgba(c[0], c[1], c[2], a === undefined ? 1 : a); }
function mix(a, b, t) { return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]; }

function logo(now) {
	const A = lg.amp * 0.55 * LOGO.pitch, t = now / 1000;
	LOGO.cols.forEach((n, k) => {
		const y0 = LOGO.y + ((LOGO.cols[1] - n) / 2) * LOGO.pitch;
		const dy = A < 0.01 ? 0 : A * Math.sin(t * 5.2 - k * 0.866 * 2.2);
		for (let r = 0; r < n; r++) {
			rgba(isD(k, r) ? C.vermilion : C.cream);
			mgraphics.ellipse(LOGO.x + k * LOGO.pitch - LOGO.r, y0 + r * LOGO.pitch - LOGO.r + dy, 2 * LOGO.r, 2 * LOGO.r);
			mgraphics.fill();
		}
	});
}

function controls(w, h) {
	const cy = HEADER + (h - HEADER) / 2;
	const half = w / 2;
	// play: turquoise while the server runs (agents); structure when off, warm grey on hover. Static: the
	// breathing (0.72 to 1 opacity, 30 redraws a second) kept Max at 15-20% CPU instead of 2-3% while idle.
	const ps = 9 + hov[0] * 1.2;
	const pcx = half / 2 + 4;
	if (running) rgba(C.turquoise, 0.86);
	else rgba(mix(C.structure, C.grey, hov[0]));
	mgraphics.move_to(pcx - ps * 0.42, cy - ps / 2);
	mgraphics.line_to(pcx + ps * 0.58, cy);
	mgraphics.line_to(pcx - ps * 0.42, cy + ps / 2);
	mgraphics.close_path();
	mgraphics.fill();
	// stop: vermilion when stopped (it needs you); structure while running, warm grey on hover
	const ss = 7.5 + hov[1] * 1.2;
	const scx = half + half / 2 - 4;
	rgba(running ? mix(C.structure, C.grey, hov[1]) : C.vermilion);
	mgraphics.rectangle(scx - ss / 2, cy - ss / 2, ss, ss);
	mgraphics.fill();
	// state, under the glyphs: names in cream at 50 %
	mgraphics.select_font_face("Ableton Sans Light");
	mgraphics.set_font_size(7.5);
	const label = running ? "running" : "stopped";
	const tw = mgraphics.text_measure(label)[0];
	rgba(C.cream, 0.5);
	mgraphics.move_to((running ? pcx : scx) - tw / 2, h - 4);
	mgraphics.show_text(label);
}

function paint() {
	const now = Date.now();
	const [w, h] = mgraphics.size;
	rgba(C.panel);
	mgraphics.rectangle(0, 0, w, h);
	mgraphics.fill();
	logo(now);
	mgraphics.select_font_face("Ableton Sans Light");
	mgraphics.set_font_size(12);
	rgba(C.cream, 0.5);
	mgraphics.move_to(LOGO.x + 3 * LOGO.pitch + 4, M + 11);
	mgraphics.show_text("max9cli");
	controls(w, h);
}

// one task drives the hover easing and the mark's Wave; it stops when nothing moves
function frame() {
	const now = Date.now();
	const dt = Math.min(0.1, lastTick ? (now - lastTick) / 1000 : 0.033);
	lastTick = now;
	for (let i = 0; i < 2; i++) {
		const target = zone === i ? 1 : 0;
		hov[i] += (target - hov[i]) * Math.min(1, dt * 11);
		if (Math.abs(hov[i] - target) < 0.005) hov[i] = target;
	}
	const lt = zone === 2 ? 1 : 0;
	lg.amp += (lt - lg.amp) * Math.min(1, dt * (lt ? 7 : 4));
	if (lg.amp < 0.004 && !lt) lg.amp = 0;
	mgraphics.redraw();
	const still = hov[0] === (zone === 0 ? 1 : 0) && hov[1] === (zone === 1 ? 1 : 0) && lg.amp === 0;
	if (still) { tick.cancel(); lastTick = 0; }
}

function wake() {
	if (!tick.running) { lastTick = 0; tick.repeat(); }
}

function setRunning(v) {
	running = v ? 1 : 0;
	wake();
	mgraphics.redraw();
}

function zoneAt(x, y) {
	if (y < HEADER) return x <= LOGO.x + 3 * LOGO.pitch + 2 ? 2 : -1;
	return x < mgraphics.size[0] / 2 ? 0 : 1;
}

function onclick(x, y) {
	const z = zoneAt(x, y);
	if (z === 0 && !running) {
		setRunning(1);
		outlet(0, "script", "start");
	} else if (z === 1 && running) {
		setRunning(0);
		outlet(0, "script", "stop");
	}
}

function onidle(x, y) {
	const z = zoneAt(x, y);
	if (z !== zone) { zone = z; wake(); }
}

function onidleout() {
	if (zone !== -1) { zone = -1; wake(); }
}

function msg_int(v) { setRunning(v); }

function anything(...args) {
	if (messagename === "running" && args.length) setRunning(args[0]);
}

// Ask max9cli.server (0.3.1) for its state at open and after every script reload: it answers "running 0|1",
// which arrives here as an int. Until then the face shows the server as stopped.
let askTask = null;                                             // kept referenced until it has run
function askState() {
	askTask = new Task(() => outlet(0, "status"));
	askTask.schedule(100);
}
function loadbang() { askState(); }
askState();

// Box deleted: stop and free both Tasks, or the 33 ms frame task kept calling redraw on a dead box.
function notifydeleted() {
	tick.cancel();
	tick.freepeer();
	if (askTask) {
		askTask.cancel();
		askTask.freepeer();
	}
}
