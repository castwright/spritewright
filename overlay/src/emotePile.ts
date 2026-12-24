// Where emotes land: on the bottom edge, or on ones that got there first.
// It's all worked out when an effect starts, so a landing is a formula of time
// like the flight is, and a dropped frame still changes nothing.

import { FADE, STAGE_WIDTH, type Flyer } from "./emoteModel";

/** A flyer's landing. Times are milliseconds. */
export interface Landing {
  at: number; // when it first touches down
  x: number; // where
  angle: number;
  speed: number; // of the first bounce, px/s
  settled: number; // when it's done bouncing
  restX: number; // and where that leaves it
  restY: number;
  restAngle: number;
  on: Flyer | null; // what it's lying on; null for the bottom edge
}

/** How long an emote lies there, unless something on top of it needs it longer. */
const LIE = 5000;
/** As much of the canvas as a pile may fill. What's over spills off the bottom. */
const PILE_HEIGHT = 0.25;
const BOUNCES = [1, 0.45, 0.2]; // each one's speed, of the first
const BOUNCE_GRAVITY = 1800;
const MAX_BOUNCE = 520; // px/s
const OVERLAP = 0.8; // emotes have see-through corners, so they nest a little

/** touching is when f comes down to y, in seconds since its flight began, or null for never. */
function touching(f: Flyer, y: number): number | null {
  const from = f.target?.y ?? f.y;
  if (f.gravity === 0) return f.vy > 0 && y >= from ? (y - from) / f.vy : null;
  const root = f.vy * f.vy + 2 * f.gravity * (y - from);
  return root < 0 ? null : (Math.sqrt(root) - f.vy) / f.gravity;
}

/** land plans where f ends up among the ones that are down before it, or null for off the bottom or the sides. */
function land(f: Flyer, down: Flyer[], now: number, height: number): Landing | null {
  const began = f.target?.drop ?? f.born;
  const from = f.target?.x ?? f.x;
  const floor = height - f.size / 2;
  const first = touching(f, floor);
  if (first === null) return null;

  // It rolls a little the way it was going, to the lowest spot in reach.
  const about = from + f.vx * first + f.vx * 0.15;
  let best = { x: about, y: -Infinity, on: null as Flyer | null, taken: true };
  for (const roll of [0, 0.35, -0.35, 0.7, -0.7]) {
    const x = about + roll * f.size;
    if (x < 0 || x > STAGE_WIDTH) continue;
    let y = floor;
    let on: Flyer | null = null;
    let taken = false; // by one that lands here just after it
    for (const d of down) {
      const reach = ((f.size + d.size) / 2) * OVERLAP;
      const dx = Math.abs(d.land!.restX - x);
      if (dx >= reach) continue;
      const over = d.land!.restY - Math.sqrt(reach * reach - dx * dx);
      if (over >= y) continue;
      const at = began + (touching(f, over) ?? 0) * 1000;
      if (d.born + d.life - FADE <= at) continue; // it's on its way out
      if (d.land!.at > at) {
        taken = true;
        continue;
      }
      y = over;
      on = d;
    }
    if (taken === best.taken ? y > best.y : best.taken) best = { x, y, on, taken };
  }
  if (best.y < height * (1 - PILE_HEIGHT)) return null;
  const t = touching(f, best.y);
  if (t === null) return null;
  const at = began + t * 1000;
  if (at <= now) return null; // it's already on its way past
  const speed = Math.min((f.vy + f.gravity * t) * 0.45, MAX_BOUNCE);
  const angle = f.angle + f.spin * t;
  const settled = at + BOUNCES.reduce((ms, b) => ms + ((2 * speed * b) / BOUNCE_GRAVITY) * 1000, 0);
  // Roughly the right way up, so a pile of faces is still faces.
  const restAngle = Math.round(angle / (Math.PI * 2)) * Math.PI * 2 + f.tilt;
  return { at, x: from + f.vx * t, angle, speed, settled, restX: best.x, restY: best.y, restAngle, on: best.on };
}

/**
 * settle plans the landing of everything that's still up at now. What's
 * already down stays put, for as long as anything will be lying on it.
 */
export function settle(flyers: Flyer[], now: number, height: number): void {
  const down = flyers.filter((f) => isDown(f, now));
  const up = flyers.filter((f) => f.lands && !isDown(f, now));
  const lands = new Map(up.map((f) => [f, (f.target?.drop ?? f.born) + (touching(f, height - f.size / 2) ?? 0) * 1000]));
  up.sort((a, b) => lands.get(a)! - lands.get(b)!);
  for (const f of up) {
    f.land = land(f, down, now, height) ?? undefined;
    if (f.land) {
      f.life = f.land.settled + LIE - f.born;
      down.push(f);
    } else {
      const gone = touching(f, height + f.size); // past the bottom edge
      if (gone !== null) f.life = (f.target?.drop ?? f.born) + gone * 1000 - f.born;
    }
  }
  // Last down first, so whatever holds something up outlasts it.
  down.sort((a, b) => b.land!.at - a.land!.at);
  for (const f of down) {
    const on = f.land!.on;
    if (on) on.life = Math.max(on.life, f.born + f.life - on.born);
  }
}

/** isDown is whether f has landed by now. */
export function isDown(f: Flyer, now: number): boolean {
  return f.land !== undefined && f.land.at <= now;
}

/** leave has f fade out from now, if it wasn't already. */
export function leave(f: Flyer, now: number): void {
  f.life = Math.min(f.life, now + FADE - f.born);
}

/** resting is where a landed f is, ms after it touched down. */
export function resting(l: Landing, ms: number): { x: number; y: number; angle: number } {
  const p = l.settled > l.at ? Math.min(1, ms / (l.settled - l.at)) : 1;
  const eased = 1 - (1 - p) ** 2;
  let up = 0;
  let t = ms / 1000;
  for (const b of BOUNCES) {
    const v = l.speed * b;
    const lasts = (2 * v) / BOUNCE_GRAVITY;
    if (t < lasts) {
      up = v * t - (BOUNCE_GRAVITY * t * t) / 2;
      break;
    }
    t -= lasts;
  }
  return { x: l.x + (l.restX - l.x) * eased, y: l.restY - up, angle: l.angle + (l.restAngle - l.angle) * eased };
}
