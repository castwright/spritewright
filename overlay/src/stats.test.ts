import { describe, expect, it } from "vitest";
import { FrameTimes, statsText } from "./stats";

/** run draws a frame every gap ms from start up to and including end. */
function run(f: FrameTimes, start: number, end: number, gap: number) {
  for (let t = start; t <= end; t += gap) f.frame(t);
}

describe("FrameTimes", () => {
  it("has nothing to say before there are two frames", () => {
    const f = new FrameTimes();
    expect(f.read(0)).toEqual({ fps: 0, slowest: 0 });
    f.frame(10);
    expect(f.read(10)).toEqual({ fps: 0, slowest: 0 });
  });

  it("counts frames over the last second", () => {
    const f = new FrameTimes();
    run(f, 0, 2000, 20);
    expect(f.read(2000)).toEqual({ fps: 50, slowest: 20 });
    run(f, 2040, 4000, 40);
    expect(f.read(4000).fps).toBe(25);
  });

  it("is right in its first second", () => {
    const f = new FrameTimes();
    run(f, 500, 700, 10);
    expect(f.read(700).fps).toBe(100);
  });

  it("remembers a slow frame for five seconds", () => {
    const f = new FrameTimes();
    run(f, 0, 1000, 10);
    run(f, 1250, 6240, 10);
    expect(f.read(6240)).toEqual({ fps: 100, slowest: 250 });
    f.frame(6250);
    expect(f.read(6250).slowest).toBe(10);
  });

  it("drops to nothing when frames stop", () => {
    const f = new FrameTimes();
    run(f, 0, 1000, 10);
    expect(f.read(9000)).toEqual({ fps: 0, slowest: 0 });
  });

  it("starts over after a reset", () => {
    const f = new FrameTimes();
    run(f, 0, 1000, 10);
    f.reset();
    run(f, 60000, 60500, 10);
    expect(f.read(60500)).toEqual({ fps: 100, slowest: 10 });
  });
});

describe("statsText", () => {
  it("rounds for reading", () => {
    expect(statsText({ fps: 59.7, slowest: 21.04, count: 100 }, "avatars")).toBe("60 fps · slowest 21.0 ms · 100 avatars");
  });
});
