import { describe, expect, it } from "vitest";
import { MAX_FLYERS, STAGE_WIDTH, launch, pose, prune, remove, type Flyer } from "./emoteModel";
import { isDown } from "./emotePile";
import type { EmoteBurst } from "./wire";

const HEIGHT = 1080;
const PRESETS = ["explode", "fountain", "rain", "firework", "spell"] as const;

function seeded(seed = 1): () => number {
  return () => {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  };
}

const random = seeded(7);

function burst(preset: EmoteBurst["preset"], over: Partial<EmoteBurst> = {}): EmoteBurst {
  return { preset, count: 60, size: 60, spread_ms: 3000, shells: 3, text: "GG", land: true, ...over };
}

function fly(b: EmoteBurst, now = 1000): Flyer[] {
  const out: Flyer[] = [];
  launch(out, b, now, HEIGHT, random);
  return out;
}

const landing = (f: Flyer[]) => f.filter((x) => x.land);

describe("landing", () => {
  it.each(PRESETS)("%s lands on the bottom edge, inside the canvas", (preset) => {
    const f = landing(fly(burst(preset)));
    expect(f.length).toBeGreaterThan(5);
    for (const x of f) {
      const lying = pose(x, x.land!.settled + 1)!;
      expect(lying.y).toBeLessThanOrEqual(HEIGHT - x.size / 2 + 0.01);
      expect(lying.y).toBeGreaterThanOrEqual(HEIGHT * 0.75);
      expect(lying.x).toBeGreaterThanOrEqual(0);
      expect(lying.x).toBeLessThanOrEqual(STAGE_WIDTH);
      expect(Math.cos(lying.angle)).toBeGreaterThan(0.93); // near enough upright
      expect(pose(x, x.land!.settled + 1500)).toEqual(lying); // and stays put
    }
  });

  it.each(PRESETS)("%s doesn't when it isn't asked to", (preset) => {
    expect(landing(fly(burst(preset, { land: undefined })))).toHaveLength(0);
  });

  it("never jumps on the way", () => {
    for (const preset of PRESETS) {
      for (const x of landing(fly(burst(preset)))) {
        for (let t = x.land!.at - 200; t < x.land!.settled + 100; t += 5) {
          const [a, b] = [pose(x, t), pose(x, t + 5)];
          if (a && b) expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeLessThan(15);
        }
      }
    }
  });

  it("bounces", () => {
    const x = landing(fly(burst("explode")))[0]!;
    const { at, settled, restY } = x.land!;
    const highest = Math.min(...Array.from({ length: 100 }, (_, i) => pose(x, at + ((settled - at) * i) / 100)!.y));
    expect(highest).toBeLessThan(restY - 20);
  });

  it("piles up, no higher than a quarter of the canvas, and spills the rest", () => {
    const f: Flyer[] = [];
    // All of it down the middle.
    for (let i = 0; i < 4; i++) launch(f, burst("fountain", { count: 140 }), i, HEIGHT, random);
    const top = Math.min(...landing(f).map((x) => x.land!.restY));
    expect(top).toBeLessThan(HEIGHT - 150);
    expect(top).toBeGreaterThanOrEqual(HEIGHT * 0.75);
    const spilled = f.filter((x) => !x.land);
    expect(spilled.length).toBeGreaterThan(10);
    for (const x of spilled) expect(pose(x, x.born + x.life - 1)!.y).toBeGreaterThan(HEIGHT);
  });

  it("what's already spilling isn't pulled back up by the next effect", () => {
    const f: Flyer[] = [];
    for (let i = 0; i < 4; i++) launch(f, burst("fountain", { count: 140 }), i, HEIGHT, random);
    const before = new Map<Flyer, number>();
    let falling = 0;
    for (let now = 2000; now < 12_000; now += 100) {
      before.clear();
      for (const x of f) if (pose(x, now)) before.set(x, pose(x, now)!.y);
      launch(f, burst("explode", { count: 1 }), now, HEIGHT, random);
      for (const [x, y] of before) {
        const after = pose(x, now);
        if (after) expect(after.y).toBeCloseTo(y, 5);
        if (after && after.y > HEIGHT * 0.9 && !x.land) falling++;
      }
    }
    expect(falling).toBeGreaterThan(0);
  });

  it("nothing's left in mid-air when what's under it goes", () => {
    const f: Flyer[] = [];
    for (let i = 0; i < 6; i++) {
      launch(f, burst("explode", { count: 60 }), i * 1500, HEIGHT, random);
      for (const x of landing(f)) {
        const on = x.land!.on;
        if (on && x.born + x.life > i * 1500) expect(on.born + on.life).toBeGreaterThanOrEqual(x.born + x.life);
      }
    }
  });

  it("goes away in the end", () => {
    const f: Flyer[] = [];
    for (let i = 0; i < 10; i++) launch(f, burst("rain", { count: 40 }), i * 1000, HEIGHT, random);
    expect(prune(f, 90_000)).toHaveLength(0);
  });

  it("a new effect that needs the room clears the pile", () => {
    let f = fly(burst("rain", { count: 300 }), 0);
    const now = 6500;
    f = prune(f, now);
    const down = f.filter((x) => isDown(x, now));
    expect(down.length).toBeGreaterThan(150);
    const big = burst("rain", { count: 500 });
    launch(f, big, now, HEIGHT, random);
    expect(f.filter((x) => x.burst === big)).toHaveLength(500);
    f = prune(f, now + 500);
    expect(f.length).toBeLessThanOrEqual(MAX_FLYERS);
    expect(f.some((x) => down.includes(x))).toBe(false);
    // Nobody lands on what's leaving.
    expect(landing(f).some((x) => x.land!.on && down.includes(x.land!.on))).toBe(false);
  });

  it("taking emotes away takes what was lying on them too", () => {
    const f = fly(burst("fountain", { count: 200 }), 0);
    const now = 8000;
    const bottom = landing(f).filter((x) => isDown(x, now) && landing(f).some((y) => isDown(y, now) && y.land!.on === x));
    expect(bottom.length).toBeGreaterThan(0);
    const left = remove(f, (x) => bottom.includes(x), now, HEIGHT);
    expect(left).toHaveLength(f.length - bottom.length);
    for (const x of prune(left, now + 401)) expect(bottom).not.toContain(x.land?.on);
  });

  it("plans the biggest effects quickly", () => {
    const f: Flyer[] = [];
    launch(f, burst("rain", { count: 300 }), 0, HEIGHT, random);
    const start = performance.now();
    launch(f, burst("explode", { count: 250 }), 3000, HEIGHT, random);
    expect(performance.now() - start).toBeLessThan(100); // a few, really: this is for a slow CI machine
  });
});
