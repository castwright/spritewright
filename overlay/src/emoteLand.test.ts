import { describe, expect, it } from "vitest";
import { MAX_HEIGHT, MAX_PILE, PILE_MS, Ground, staysAt } from "./emoteLand";
import { AIR_MS, FADE, MAX_FLYERS, STAGE_WIDTH, launch, pose, prune, type Flyer } from "./emoteModel";
import type { EmoteBurst } from "./wire";

const HEIGHT = 1080;

function seeded(seed = 1): () => number {
  return () => {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  };
}

function burst(preset: EmoteBurst["preset"], over: Partial<EmoteBurst> = {}): EmoteBurst {
  return { preset, count: 60, size: 60, spread_ms: 1500, land: true, ...over };
}

/** The biggest each preset gets, as internal/emotes/plan.go makes them at its top level. */
const BIGGEST: EmoteBurst[] = [
  burst("explode", { count: 250, size: 96, spread_ms: 0 }),
  burst("fountain", { count: 300, size: 96, spread_ms: 8000 }),
  burst("rain", { count: 400, size: 96, spread_ms: 10000 }),
  burst("firework", { count: 320, size: 96, spread_ms: 4200, shells: 7 }),
  burst("spell", { text: "CONGRATULATIONS!", size: 96, spread_ms: 6000 }),
];

/** World is the page without PixiJS: what EmoteView.sync does to flyers each frame. */
class World {
  flyers: Flyer[] = [];
  ground = new Ground(HEIGHT);
  now = 0;

  launch(b: EmoteBurst, random = seeded()): void {
    launch(this.flyers, b, this.now, HEIGHT, random);
  }

  /** run draws frames until, every frame ms, calling each after it. */
  run(until: number, frame = 1000 / 60, each: (w: World) => void = () => {}): void {
    while (this.now < until) {
      this.now = Math.min(until, this.now + frame);
      this.flyers = prune(this.flyers, this.now);
      this.ground.update(this.flyers, this.now);
      each(this);
    }
  }

  get piled(): Flyer[] {
    return this.flyers.filter((f) => f.body?.rest != null);
  }
}

describe("landing", () => {
  for (const preset of ["explode", "fountain", "rain", "firework", "spell"] as const) {
    it(`${preset}: lands on the bottom edge, inside the canvas, then fades`, () => {
      const w = new World();
      w.launch(burst(preset, { text: "GG" }));
      const landers = w.flyers.filter((f) => f.land);
      expect(landers.length).toBeGreaterThan(0);
      let rested = 0;
      let lowest = 0;
      w.run(9000, undefined, (w) => {
        for (const f of w.piled) {
          const p = pose(f, w.now)!;
          lowest = Math.max(lowest, p.y + p.size / 2);
          expect(p.x - p.size / 2).toBeGreaterThanOrEqual(-0.001);
          expect(p.x + p.size / 2).toBeLessThanOrEqual(STAGE_WIDTH + 0.001);
        }
        rested = Math.max(rested, w.piled.length);
      });
      // Everything gets to rest, a good part of it together, and the bottom ones sit on the edge.
      expect(landers.filter((f) => f.body?.since == null)).toEqual([]);
      expect(rested).toBeGreaterThan(landers.length / 3);
      expect(lowest).toBeCloseTo(HEIGHT, 0);
      w.run(9000 + PILE_MS + FADE + 2000);
      expect(w.flyers).toHaveLength(0);
    });
  }

  it("a firework's shells burst rather than land", () => {
    const f: Flyer[] = [];
    launch(f, burst("firework", { count: 63, shells: 3 }), 0, HEIGHT, seeded());
    expect(f.filter((x) => !x.land)).toHaveLength(3);
  });

  it("does nothing to effects that don't land", () => {
    const w = new World();
    w.launch(burst("rain", { land: false }));
    const before = w.flyers.map((f) => ({ ...f }));
    w.run(1500);
    expect(w.flyers.every((f) => !f.land && !f.body)).toBe(true);
    expect(before.every((f) => f.life < AIR_MS)).toBe(true);
  });

  it("bounces before it settles, and stays put once it has", () => {
    const w = new World();
    w.launch(burst("rain", { count: 1 }));
    const f = w.flyers[0]!;
    const ys: number[] = [];
    w.run(4000, undefined, () => ys.push(pose(f, w.now)!.y));
    const floor = HEIGHT - f.size / 2;
    const first = ys.findIndex((y) => y >= floor - 0.001);
    expect(first).toBeGreaterThan(0);
    // Up off the floor after the first touch, and back down onto it.
    const peak = Math.min(...ys.slice(first));
    expect(peak).toBeLessThan(floor - 5);
    expect(ys.at(-1)).toBeCloseTo(floor);
    expect(f.body!.rest).not.toBeNull();
    const at = { ...f.body! };
    w.run(5000);
    expect(f.body!.x).toBe(at.x);
    expect(f.body!.y).toBe(at.y);
  });

  it("piles up: what lands on an emote rests on it", () => {
    const w = new World();
    const drop = (x: number) => {
      w.launch(burst("rain", { count: 1, spread_ms: 0 }));
      Object.assign(w.flyers.at(-1)!, { x, vx: 0, vy: 1000 });
    };
    drop(500);
    w.run(1500);
    drop(500);
    w.run(3500);
    const [low, high] = w.flyers;
    expect(low!.body!.rest).not.toBeNull();
    expect(high!.body!.rest).not.toBeNull();
    expect(high!.body!.y).toBeLessThan(low!.body!.y - low!.size / 2);
  });

  it("spreads into a heap rather than a tower", () => {
    const w = new World();
    let floor = 0;
    const watch = (w: World) => {
      floor = Math.max(floor, w.piled.filter((f) => f.body!.y + f.size / 2 > HEIGHT - 1).length);
    };
    // 40 dropped on about the same spot would stand one or two on the floor if nothing rolled off.
    const random = seeded(3);
    for (let i = 0; i < 40; i++) {
      w.launch(burst("rain", { count: 1, spread_ms: 0 }), seeded(i + 1));
      Object.assign(w.flyers.at(-1)!, { x: 950 + random() * 20, vx: random() * 40 - 20, vy: 1000 });
      w.run(w.now + 60, undefined, watch);
    }
    w.run(w.now + 3000, undefined, watch);
    expect(floor).toBeGreaterThanOrEqual(6);
  });

  it("what a moderator removes leaves the pile, and what was on it falls", () => {
    const w = new World();
    const drop = (x: number) => {
      w.launch(burst("rain", { count: 1, spread_ms: 0 }));
      Object.assign(w.flyers.at(-1)!, { x, vx: 0, vy: 1000 });
    };
    drop(500);
    w.run(1500);
    drop(500);
    w.run(3500);
    const [low, high] = w.flyers as [Flyer, Flyer];
    expect(high.body!.y).toBeLessThan(low.body!.y - low.size / 2);
    w.flyers = [high]; // as EmoteView.sync does with an emote whose image was dropped
    w.run(5000);
    expect(high.body!.rest).not.toBeNull();
    expect(high.body!.y).toBeCloseTo(HEIGHT - high.size / 2);
    expect(high.body!.x).toBeCloseTo(low.body!.x);
  });

  it("can't grow without limit: the ones that settled first fade first", () => {
    const w = new World();
    let most = 0;
    const thinned = new Set<Flyer>();
    // Small ones, so it's the count that stops them and not the height.
    for (let i = 0; i < 4; i++) w.launch(burst("rain", { count: 60, size: 20, spread_ms: 2000 }), seeded(i + 1));
    w.run(9000, undefined, (w) => {
      const staying = w.flyers.filter((f) => staysAt(f, w.now));
      most = Math.max(most, staying.length);
      for (const f of w.flyers) {
        // Fading before its time: the cap took it, and nothing that settled
        // earlier is still staying.
        const early = f.body?.since != null && f.born + f.life < f.body.since + PILE_MS + FADE - 1;
        if (!early || thinned.has(f)) continue;
        thinned.add(f);
        for (const s of staying) expect(s.body!.since!).toBeGreaterThanOrEqual(f.body!.since!);
      }
    });
    expect(most).toBe(MAX_PILE);
    expect(thinned.size).toBeGreaterThan(50);
  });

  it("ends up the same whatever the frame rate", () => {
    const rest = (frame: () => number) => {
      const w = new World();
      w.launch(burst("explode", { count: 80 }));
      let t = 0;
      while (t < 5000) {
        t = Math.min(5000, t + frame());
        w.run(t, t - w.now);
      }
      return w.flyers.map((f) => f.body && [f.body.x, f.body.y]);
    };
    const jitter = seeded(7);
    const at60 = rest(() => 1000 / 60);
    expect(rest(() => 1000 / 144)).toEqual(at60);
    expect(rest(() => 4 + jitter() * 30)).toEqual(at60);
  });

  it("doesn't pile higher than MAX_HEIGHT, even with the biggest effects", () => {
    const w = new World();
    for (const b of BIGGEST) w.launch(b);
    let highest = 0;
    w.run(20_000, 1000 / 60, (w) => {
      for (const f of w.flyers) if (f.body?.rest != null && staysAt(f, w.now)) highest = Math.max(highest, HEIGHT - (f.body.y + f.size / 2));
    });
    expect(highest).toBeGreaterThan(0);
    expect(highest).toBeLessThanOrEqual(HEIGHT * MAX_HEIGHT);
  });
});

describe("keeping up", () => {
  // A sanity check, not a benchmark: the biggest of every effect at once, with
  // landing, for long enough that the pile fills and thins. What the page does
  // each frame besides drawing has to fit well inside a 60 fps frame.
  it("steps the biggest effects together in well under a frame", () => {
    const w = new World();
    for (const b of BIGGEST) w.launch(b);
    expect(w.flyers.length).toBe(MAX_FLYERS);
    let frames = 0;
    let most = 0;
    const started = performance.now();
    w.run(20_000, 1000 / 60, (w) => {
      for (const f of w.flyers) pose(f, w.now);
      most = Math.max(most, w.flyers.filter((f) => staysAt(f, w.now)).length);
      frames++;
    });
    const each = (performance.now() - started) / frames;
    expect(most).toBeLessThanOrEqual(MAX_PILE);
    // Under 0.1 ms on a laptop. 4 ms, a quarter of a 60 fps frame, leaves room
    // for a slow, busy CI runner; one slow frame there means nothing, so only
    // the average counts.
    expect(each).toBeLessThan(4);
  });
});
