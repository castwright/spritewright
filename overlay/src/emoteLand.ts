// Landing, without PixiJS: emotes that land hit the bottom edge, bounce, roll
// off steep bits of the pile, settle, sit there for PILE_MS, then fade. Flight
// is a formula in emoteModel.ts; from the first touch of the floor, the pile
// or a wall, a flyer is a body stepped at a fixed rate, so how often frames
// come doesn't change where anything ends up.
//
// The pile is a height map: the floor split into BIN-wide columns, each as
// high as the emotes resting on it. It's rebuilt every step from what's
// resting, lowest first, so taking an emote out — it's fading, or a moderator
// removed it — leaves whatever was on it with nothing underneath, and that
// falls.

import { FADE, STAGE_WIDTH, pose, velocity, type Body, type Flyer } from "./emoteModel";

/** How long a settled emote stays before it fades. */
export const PILE_MS = 4000;
/** Most emotes resting at once. Past it the ones that settled first fade early. */
export const MAX_PILE = 160;
/** The highest the pile gets, times the stage's height: an emote that comes to rest above it fades straight away. */
export const MAX_HEIGHT = 0.2;
/** Steps per second. */
export const STEP_HZ = 120;

const STEP = 1000 / STEP_HZ;
const MAX_STEPS = 12; // a longer gap than this many steps is skipped, not caught up
const BIN = 8; // px of floor per height-map column
const BINS = Math.ceil(STAGE_WIDTH / BIN);
const GRAVITY = 1600; // px/s², at least, once it's a body: rain falls at a steady speed until then
const BOUNCE = 0.45; // of the speed it hit with
const FRICTION = 0.7; // of sideways speed and spin kept at each bounce
const SETTLE = 170; // px/s: slower than this onto something, and it stops
const ROLL = 220; // px/s down a slope
const ROLL_STEPS = STEP_HZ; // after this long touching things it stops rolling and stays where it is
const REPOSE = 0.6; // the steepest a pile stands, rise over run: about 30°
const SLACK = 0.4; // how far past that it can be, times its size, before it rolls: one emote can sit on another
const FOOT = 0.4; // half of what it stands on, times its size: not quite all of it, so they nestle
const STACK = 0.8; // of its height that it adds to the pile, for the same reason

/** Ground steps the landers among flyers on a stage height px tall. */
export class Ground {
  private readonly heights = new Float64Array(BINS);
  private next: number | null = null; // the next step's number: it's due at next * STEP

  constructor(public height: number) {}

  /** update brings the landers up to now, a time in ms. */
  update(flyers: Flyer[], now: number): void {
    // Steps fall on a fixed grid of times, the same whatever the frames were.
    const due = Math.floor(now / STEP);
    if (!flyers.some((f) => f.land)) {
      this.next = due + 1; // nothing to step: an effect that doesn't land costs nothing here
      return;
    }
    if (this.next === null || due - this.next >= MAX_STEPS) this.next = due - (this.next === null ? 0 : MAX_STEPS - 1);
    for (; this.next <= due; this.next++) this.step(flyers, this.next * STEP);
  }

  /** How many emotes are resting on the pile. */
  piled(flyers: readonly Flyer[]): number {
    return flyers.reduce((n, f) => (f.body?.rest != null ? n + 1 : n), 0);
  }

  /** level is how high the pile is under x for an emote size wide: the floor is 0. */
  level(x: number, size: number): number {
    const reach = size * FOOT;
    const lo = Math.max(0, Math.floor((x - reach) / BIN));
    const hi = Math.min(BINS - 1, Math.floor((x + reach) / BIN));
    let top = 0;
    for (let i = lo; i <= hi; i++) top = Math.max(top, this.heights[i]!);
    return top;
  }

  private raise(x: number, size: number, to: number): void {
    const reach = size * FOOT;
    const lo = Math.max(0, Math.floor((x - reach) / BIN));
    const hi = Math.min(BINS - 1, Math.floor((x + reach) / BIN));
    for (let i = lo; i <= hi; i++) this.heights[i] = Math.max(this.heights[i]!, to);
  }

  private step(flyers: Flyer[], t: number): void {
    const dt = STEP / 1000;
    this.rebuild(flyers, t);
    let settled = 0;
    for (const f of flyers) {
      if (!f.land || t < f.born || t >= f.born + f.life) continue;
      if (!f.body) this.touch(f, t);
      const b = f.body;
      if (!b) continue;
      if (b.rest === null) this.move(f, b, t, dt);
      if (b.since !== null) settled++;
    }
    if (settled > MAX_PILE) this.thin(flyers, t);
  }

  /**
   * rebuild makes the height map from what's resting, and wakes what's lost
   * its footing. What's fading holds nothing up: what's on it comes down
   * through it, so the pile sinks as it goes rather than leaving a ledge.
   */
  private rebuild(flyers: Flyer[], t: number): void {
    this.heights.fill(0);
    const resting = flyers.filter((f) => f.body?.rest != null && staysAt(f, t));
    resting.sort((a, b) => bottom(b) - bottom(a)); // lowest first
    for (const f of resting) {
      const b = f.body!;
      const under = this.level(b.x, f.size);
      const at = this.height - bottom(f); // how high its bottom is
      if (at > under + 1) {
        b.rest = null; // what held it up has gone
        continue;
      }
      this.raise(b.x, f.size, at + half(f) * 2 * STACK);
    }
  }

  /** touch turns a flyer into a body when it reaches the floor, the pile or a side. */
  private touch(f: Flyer, t: number): void {
    if (f.target && t <= f.target.drop) return;
    const p = pose(f, t);
    if (!p) return;
    const { vx, vy } = velocity(f, t);
    const r = half(f);
    const top = this.height - this.level(p.x, f.size);
    const floor = vy > 0 && p.y + r >= top;
    const side = (p.x - f.size / 2 < 0 && vx < 0) || (p.x + f.size / 2 > STAGE_WIDTH && vx > 0);
    if (!floor && !side) return;
    f.body = { x: p.x, y: Math.min(p.y, top - r), vx, vy, angle: p.angle, spin: f.spin, rest: null, since: null, touching: 0 };
  }

  private move(f: Flyer, b: Body, t: number, dt: number): void {
    const r = half(f);
    const w = f.size / 2;
    b.vy += Math.max(f.gravity, GRAVITY) * dt;
    b.x += b.vx * dt;
    b.y += b.vy * dt;
    b.angle += b.spin * dt;
    if (b.x < w) {
      b.x = w;
      b.vx = Math.abs(b.vx) * BOUNCE;
    } else if (b.x > STAGE_WIDTH - w) {
      b.x = STAGE_WIDTH - w;
      b.vx = -Math.abs(b.vx) * BOUNCE;
    }
    let under = this.level(b.x, f.size);
    if (b.y + r - (this.height - under) > r) {
      // Into the side of the pile, not onto it: bounce off rather than climb it.
      b.x -= b.vx * dt;
      b.vx = -b.vx * BOUNCE;
      under = this.level(b.x, f.size);
    }
    const top = this.height - under;
    if (b.vy < 0 || b.y + r < top) return;
    b.y = top - r;
    b.touching++;
    if (b.vy >= SETTLE && b.touching < ROLL_STEPS) {
      b.vy = -b.vy * BOUNCE;
      b.vx *= FRICTION;
      b.spin *= FRICTION;
      return;
    }
    b.vy = 0;
    // Somewhere steeper than a pile stands: roll down it rather than balance there.
    const left = this.steep(b.x, under, f.size, -1);
    const right = this.steep(b.x, under, f.size, 1);
    if (Math.max(left, right) > f.size * SLACK && b.touching < ROLL_STEPS) {
      const way = left === right ? (f.image % 2 ? 1 : -1) : left > right ? -1 : 1;
      b.vx = way * ROLL;
      b.spin = b.vx / Math.max(r, 1);
      return;
    }
    b.vx = 0;
    b.spin = 0;
    b.rest = t;
    if (b.since === null) {
      b.since = t;
      f.life = t + PILE_MS + FADE - f.born;
    }
    if (under > this.height * MAX_HEIGHT) f.life = Math.min(f.life, t + FADE - f.born); // too high: fade now
    else this.raise(b.x, f.size, under + r * 2 * STACK);
  }

  /** steep is how far the pile drops below a REPOSE slope from under at x, looking one way. */
  private steep(x: number, under: number, size: number, way: 1 | -1): number {
    let most = 0;
    for (const k of [0.75, 1.5, 3, 5]) {
      const d = size * k;
      const at = x + way * d;
      if (at < 0 || at > STAGE_WIDTH) break; // a wall holds it up
      most = Math.max(most, under - d * REPOSE - this.level(at, size * 0.3));
    }
    return most;
  }

  /**
   * thin starts the emotes that settled first fading until MAX_PILE are left,
   * so the pile can't grow without end. One knocked loose and still falling
   * counts: it's on its way back.
   */
  private thin(flyers: Flyer[], t: number): void {
    const staying = flyers.filter((f) => staysAt(f, t));
    staying.sort((a, b) => a.body!.since! - b.body!.since!);
    for (const f of staying.slice(0, staying.length - MAX_PILE)) f.life = t + FADE - f.born;
  }
}

/** staysAt says f has settled and isn't fading yet at t: what the cap counts. */
export function staysAt(f: Flyer, t: number): boolean {
  return f.body?.since != null && f.born + f.life - FADE > t;
}

/** half is half of how tall f is drawn: wide emotes are drawn shorter. */
function half(f: Flyer): number {
  return (f.size * (f.tall ?? 1)) / 2;
}

/** bottom is where f's lowest edge is, y down. */
function bottom(f: Flyer): number {
  return f.body!.y + half(f);
}
