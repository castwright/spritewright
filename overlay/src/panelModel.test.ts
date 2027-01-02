import { describe, expect, it } from "vitest";
import { cooling, drawn, fit, left, note } from "./panelModel";

const frame = (width: number, height: number, on: [number, number][]) => {
  const rgba = new Uint8ClampedArray(width * height * 4);
  for (const [x, y] of on) rgba[(y * width + x) * 4 + 3] = 255;
  return rgba;
};

describe("left", () => {
  it("counts a code down, and stops at nothing", () => {
    expect(left(300_000, 0)).toBe("It runs out in 5:00.");
    expect(left(300_000, 234_500)).toBe("It runs out in 1:06.");
    expect(left(1_000, 9_000)).toBe("It runs out in 0:00.");
  });
});

describe("drawn", () => {
  it("crops to the art", () => {
    expect(drawn(frame(10, 8, [[3, 2], [6, 5]]), 10, 8)).toEqual({ x: 3, y: 2, width: 4, height: 4 });
  });
  it("keeps an empty frame whole", () => {
    expect(drawn(frame(4, 4, []), 4, 4)).toEqual({ x: 0, y: 0, width: 4, height: 4 });
  });
});

describe("fit", () => {
  it("fills the square and stands on the bottom", () => {
    expect(fit({ x: 0, y: 0, width: 20, height: 10 }, 100)).toEqual({ x: 0, y: 50, width: 100, height: 50 });
    expect(fit({ x: 0, y: 0, width: 5, height: 10 }, 100)).toEqual({ x: 25, y: 0, width: 50, height: 100 });
  });
});

describe("cooling", () => {
  it("counts down in whole seconds", () => {
    expect(cooling(undefined, 5, 1000)).toBe(0);
    expect(cooling(1000, 5, 1000)).toBe(5);
    expect(cooling(1000, 5, 5100)).toBe(1);
    expect(cooling(1000, 5, 9000)).toBe(0);
  });
});

describe("note", () => {
  const you = { name: "a", pack: "", sprite: "", color: "", on_screen: false, hero: false };
  it("says what's on screen", () => {
    const hero = { id: "questwright", name: "", frame: { width: 1, height: 1 }, idle: { row: 0, frames: 1, fps: 1 }, avatars: [] };
    expect(note({ ...you, on_screen: true, hero: true }, hero)).toBe("You're on screen as your Questwright hero.");
    expect(note({ ...you, on_screen: true, hero: true })).toContain("offline"); // an older Spritewright, where a pick waits
    expect(note({ ...you, on_screen: true }, hero)).toBe("You're on screen.");
    expect(note({ ...you, on_screen: true })).toBe("You're on screen.");
    expect(note(you)).toContain("walk on");
    expect(note({ ...you, hero: true }, hero)).toContain("not on screen yet"); // no room for their hero
  });
});
