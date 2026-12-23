import { describe, expect, it } from "vitest";
import { layout } from "./emoteFont";
import { MAX_FLYERS, STAGE_WIDTH, launch, pose, prune, type Flyer } from "./emoteModel";
import type { EmoteBurst } from "./wire";

const HEIGHT = 1080;

// seeded is a small repeatable random source.
function seeded(seed = 1): () => number {
  return () => {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  };
}

function burst(preset: EmoteBurst["preset"], over: Partial<EmoteBurst> = {}): EmoteBurst {
  return { preset, count: 60, size: 60, spread_ms: 3000, ...over };
}

function fly(b: EmoteBurst, now = 1000): Flyer[] {
  const out: Flyer[] = [];
  launch(out, b, now, HEIGHT, seeded());
  return out;
}

const up = (f: Flyer[], t: number) => f.map((x) => pose(x, t)).filter((p) => p !== null);

describe("layout", () => {
  it("places lit cells, one column between letters", () => {
    const { cells, cols } = layout("I!");
    expect(cols).toBe(11);
    expect(cells.filter((c) => c.letter === 0)).toHaveLength(11);
    expect(cells.filter((c) => c.letter === 1).every((c) => c.col === 8)).toBe(true);
    expect(layout("")).toEqual({ cells: [], cols: 0 });
  });
});

describe("launch", () => {
  it("throws as many as it's told", () => {
    for (const p of ["explode", "fountain", "rain"] as const) expect(fly(burst(p))).toHaveLength(60);
  });

  it("explode starts everything at once, in the middle", () => {
    const f = fly(burst("explode"));
    const start = up(f, 1000);
    expect(start).toHaveLength(60);
    expect(start.every((p) => p.x === STAGE_WIDTH / 2 && p.y === HEIGHT / 2)).toBe(true);
  });

  it("rain keeps coming for the spread and falls right through", () => {
    const f = fly(burst("rain"));
    expect(up(f, 1000)).toHaveLength(1);
    expect(Math.max(...f.map((x) => x.born))).toBeGreaterThan(3500);
    for (const x of f) {
      expect(pose(x, x.born)!.y).toBeLessThan(0);
      expect(pose(x, x.born + x.life - 0.01)!.y).toBeGreaterThan(HEIGHT);
    }
  });

  it("fountain goes up from the bottom and lands off screen", () => {
    for (const x of fly(burst("fountain"))) {
      expect(pose(x, x.born)!.y).toBeGreaterThan(HEIGHT);
      expect(pose(x, x.born + x.life / 2)!.y).toBeLessThan(HEIGHT * 0.5);
      expect(pose(x, x.born + x.life / 2)!.y).toBeGreaterThan(0);
      expect(pose(x, x.born + x.life - 0.01)!.y).toBeGreaterThan(HEIGHT);
    }
  });

  it("firework shells burst where they stop climbing", () => {
    const f = fly(burst("firework", { count: 63, shells: 3 }));
    expect(f).toHaveLength(63);
    const [shell, spark] = [f[0]!, f[1]!];
    expect(spark.born).toBeCloseTo(shell.born + shell.life);
    expect(spark.image).toBe(shell.image);
    const top = pose(shell, shell.born + shell.life - 0.001)!;
    expect(spark.x).toBeCloseTo(top.x, 0);
    expect(spark.y).toBeCloseTo(top.y, 0);
  });

  it("spell writes the text, holds it, then drops it", () => {
    const { cells } = layout("GG");
    const f = fly(burst("spell", { text: "GG" }));
    expect(f).toHaveLength(cells.length);
    const held = up(f, 1000 + 1200 + 1500);
    expect(new Set(held.map((p) => p.y)).size).toBe(7); // seven tidy rows
    expect(held.every((p) => p.angle === 0 && p.alpha === 1)).toBe(true);
    const mid = (Math.min(...held.map((p) => p.x)) + Math.max(...held.map((p) => p.x))) / 2;
    expect(mid).toBeCloseTo(STAGE_WIDTH / 2);
    expect(prune(f, 1000 + 1200 + 3000 + 1000)).toHaveLength(0);
  });

  it("shrinks long text to fit", () => {
    for (const p of up(fly(burst("spell", { text: "CONGRATULATIONS!", size: 96 })), 3000)) {
      expect(p.x - p.size / 2).toBeGreaterThan(0);
      expect(p.x + p.size / 2).toBeLessThan(STAGE_WIDTH);
    }
  });

  it("drops the oldest past the cap", () => {
    const f: Flyer[] = [];
    for (let i = 0; i < 5; i++) launch(f, burst("rain", { count: 250 }), i, HEIGHT, seeded());
    expect(f).toHaveLength(MAX_FLYERS);
    expect(f.filter((x) => x.burst === f[f.length - 1]!.burst)).toHaveLength(250);
  });
});

describe("pose", () => {
  it("is null before and after, and fades out at the end", () => {
    const x = fly(burst("explode"))[0]!;
    expect(pose(x, x.born - 1)).toBeNull();
    expect(pose(x, x.born + x.life)).toBeNull();
    expect(pose(x, x.born + x.life - 200)!.alpha).toBeCloseTo(0.5);
  });
});
