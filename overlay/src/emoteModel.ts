// How emote effects move, without PixiJS: launch turns a burst from the
// server into flyers, and pose says where a flyer is at a given time. Flight
// is a formula of time rather than stepped, so a dropped frame changes
// nothing. Once a flyer that lands touches the floor or a wall it becomes a
// body that emoteLand.ts steps instead. Units are pixels on a
// STAGE_WIDTH-wide canvas, y down.

import { GLYPH_HEIGHT, layout } from "./emoteFont";
import type { EmoteBurst } from "./wire";

export const STAGE_WIDTH = 1920;

/** Most emotes in the air at once. Past it the oldest go, so the newest effect is always whole. */
export const MAX_FLYERS = 600;

/** One emote in flight. Times are milliseconds. */
export interface Flyer {
  image: number; // which emote, as an index the renderer wraps around its list
  burst: EmoteBurst;
  born: number;
  life: number;
  x: number;
  y: number;
  vx: number; // px/s
  vy: number;
  gravity: number; // px/s²
  size: number;
  angle: number; // radians
  spin: number; // radians/s
  // spell only: fly here, hold until the word drops, then fall away.
  target?: { x: number; y: number; arrive: number; drop: number };
  land?: boolean; // lands on the bottom edge rather than leaving or fading in the air
  tall?: number; // height over size, once the view knows the picture: wide emotes sit lower
  body?: Body; // set once a lander has touched something
}

/** A lander after its first touch: stepped, not a formula. */
export interface Body {
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
  spin: number;
  rest: number | null; // when it last came to rest; null while it's moving
  since: number | null; // when it first came to rest, which says when it fades
  touching: number; // steps it's spent touching the floor or the pile
}

export interface Pose {
  x: number;
  y: number;
  angle: number;
  size: number;
  alpha: number;
}

const POP = 150; // grows to full size over this
export const FADE = 400; // and fades over its last this
const SPELL_IN = 1200;
const SPELL_OUT = 1000;
/** The longest a lander stays up before it gives up and fades in the air, from when it can fall. */
export const AIR_MS = 12_000;

/** launch adds a burst's flyers, on a stage height px tall. */
export function launch(flyers: Flyer[], burst: EmoteBurst, now: number, height: number, random: () => number = Math.random): void {
  const between = (lo: number, hi: number) => lo + random() * (hi - lo);
  const { size, spread_ms: spread } = burst;
  const count = burst.count ?? 0;
  const start = flyers.length;
  const add = (f: Omit<Flyer, "burst" | "size" | "angle" | "spin" | "image"> & Partial<Flyer>) =>
    flyers.push({ burst, size, image: Math.floor(random() * 1024), angle: between(-0.3, 0.3), spin: between(-2, 2), ...f });
  // rise is the speed that climbs h px against gravity g.
  const rise = (h: number, g: number) => Math.sqrt(2 * g * Math.max(h, 1));

  switch (burst.preset) {
    case "explode":
      for (let i = 0; i < count; i++) {
        const a = between(0, Math.PI * 2);
        const v = between(250, 1100);
        add({ born: now, life: between(2000, 2800), x: STAGE_WIDTH / 2, y: height / 2, vx: Math.cos(a) * v, vy: Math.sin(a) * v - 250, gravity: 700 });
      }
      break;

    case "fountain":
      for (let i = 0; i < count; i++) {
        const gravity = 1000;
        const v = rise(between(0.55, 0.95) * height, gravity);
        add({ born: now + (i / count) * spread, life: ((2 * v) / gravity) * 1000, x: STAGE_WIDTH / 2, y: height + size / 2, vx: between(-380, 380), vy: -v, gravity });
      }
      break;

    case "rain":
      for (let i = 0; i < count; i++) {
        const v = between(320, 620);
        add({ born: now + (i / count) * spread, life: ((height + size) / v) * 1000, x: between(0, STAGE_WIDTH), y: -size / 2, vx: between(-30, 30), vy: v, gravity: 0 });
      }
      break;

    case "firework": {
      const shells = Math.max(1, burst.shells ?? 1);
      const each = Math.max(1, Math.round((count - shells) / shells));
      for (let s = 0; s < shells; s++) {
        const gravity = 900;
        const x = between(0.15, 0.85) * STAGE_WIDTH;
        const top = between(0.18, 0.45) * height;
        const v = rise(height + size / 2 - top, gravity);
        const born = now + (s / shells) * spread;
        const climb = (v / gravity) * 1000;
        const image = Math.floor(random() * 1024); // a shell is one emote throughout
        // A shell bursts at the top of its climb, so it never comes down to land.
        add({ image, born, life: climb, x, y: height + size / 2, vx: 0, vy: -v, gravity, land: false });
        for (let i = 0; i < each; i++) {
          const a = (i / each) * Math.PI * 2;
          const speed = between(180, 480);
          add({ image, born: born + climb, life: between(1300, 1900), x, y: top, vx: Math.cos(a) * speed, vy: Math.sin(a) * speed, gravity: 300, size: size * 0.75 });
        }
      }
      break;
    }

    case "spell": {
      const { cells, cols } = layout(burst.text ?? "");
      // As big as the burst asks for, or as fits.
      const cell = Math.min(size, (STAGE_WIDTH * 0.92) / Math.max(cols, 1), (height * 0.85) / GLYPH_HEIGHT);
      const left = (STAGE_WIDTH - cols * cell) / 2;
      const top = (height - GLYPH_HEIGHT * cell) / 2;
      const first = Math.floor(random() * 1024);
      for (const c of cells) {
        const born = now + between(0, 400);
        const a = between(0, Math.PI * 2);
        add({
          image: first + c.letter, // one emote per letter reads better than a mix
          born,
          life: now + SPELL_IN + spread + SPELL_OUT - born,
          x: STAGE_WIDTH / 2 + Math.cos(a) * STAGE_WIDTH * 0.65,
          y: height / 2 + Math.sin(a) * STAGE_WIDTH * 0.65,
          vx: between(-60, 60),
          vy: between(-200, 0),
          gravity: 1400,
          size: cell,
          angle: 0,
          target: { x: left + (c.col + 0.5) * cell, y: top + (c.row + 0.5) * cell, arrive: now + SPELL_IN, drop: now + SPELL_IN + spread },
        });
      }
      break;
    }
  }
  if (burst.land) {
    for (const f of flyers.slice(start)) {
      if (f.land === false) continue;
      f.land = true;
      f.life = (f.target ? f.target.drop - f.born : 0) + AIR_MS;
    }
  }
  const over = flyers.length - MAX_FLYERS;
  if (over > 0) flyers.splice(0, over);
}

/** pose is where f is at now, or null before it's born and after it's gone. */
export function pose(f: Flyer, now: number): Pose | null {
  const age = now - f.born;
  if (age < 0 || age >= f.life) return null;
  const alpha = Math.min(1, (f.life - age) / FADE);
  const size = f.size * Math.min(1, 0.3 + (0.7 * age) / POP);
  if (f.body) return { x: f.body.x, y: f.body.y, angle: f.body.angle, size, alpha };
  let { x, y } = f;
  let t = age / 1000;
  if (f.target) {
    const { arrive, drop } = f.target;
    const p = Math.min(1, age / (arrive - f.born));
    const eased = 1 - (1 - p) ** 3;
    // Exactly on target once there, so rows line up to the pixel.
    x = p === 1 ? f.target.x : x + (f.target.x - x) * eased;
    y = p === 1 ? f.target.y : y + (f.target.y - y) * eased;
    if (now <= drop) return { x, y, angle: 0, size, alpha };
    t = (now - drop) / 1000;
  }
  return { x: x + f.vx * t, y: y + f.vy * t + (f.gravity * t * t) / 2, angle: f.angle + f.spin * t, size, alpha };
}

/** velocity is how fast f is going at now, in flight, px/s: what it lands with. */
export function velocity(f: Flyer, now: number): { vx: number; vy: number } {
  let t = (now - f.born) / 1000;
  if (f.target) {
    if (now <= f.target.drop) return { vx: 0, vy: 0 };
    t = (now - f.target.drop) / 1000;
  }
  return { vx: f.vx, vy: f.vy + f.gravity * t };
}

/** prune drops flyers that are done. */
export function prune(flyers: Flyer[], now: number): Flyer[] {
  return flyers.filter((f) => now < f.born + f.life);
}
