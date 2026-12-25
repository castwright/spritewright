import { describe, expect, it } from "vitest";
import { WHOLE, around, drawnBox, fit } from "./emoteBox";

/** A see-through image with one solid block on it. */
function picture(width: number, height: number, block?: { x: number; y: number; w: number; h: number }, alpha = 255) {
  const rgba = new Uint8ClampedArray(width * height * 4);
  if (block) for (let y = block.y; y < block.y + block.h; y++) for (let x = block.x; x < block.x + block.w; x++) rgba[(y * width + x) * 4 + 3] = alpha;
  return rgba;
}

describe("drawnBox", () => {
  it("finds what's drawn inside the margins", () => {
    expect(drawnBox(picture(10, 20, { x: 2, y: 5, w: 4, h: 10 }), 10, 20)).toEqual({ left: 0.2, top: 0.25, right: 0.6, bottom: 0.75 });
    expect(drawnBox(picture(8, 8, { x: 0, y: 0, w: 8, h: 8 }), 8, 8)).toEqual(WHOLE);
    expect(drawnBox(picture(4, 4, { x: 3, y: 3, w: 1, h: 1 }), 4, 4)).toEqual({ left: 0.75, top: 0.75, right: 1, bottom: 1 });
  });
  it("is null with nothing on it, or only a faint glow", () => {
    expect(drawnBox(picture(8, 8), 8, 8)).toBeNull();
    expect(drawnBox(picture(8, 8, { x: 1, y: 1, w: 6, h: 6 }, 20), 8, 8)).toBeNull();
  });
});

describe("around", () => {
  it("covers every frame, and skips the empty ones", () => {
    const low = { left: 0.4, top: 0.6, right: 0.6, bottom: 1 };
    const high = { left: 0.3, top: 0, right: 0.5, bottom: 0.4 };
    expect(around([low, null, high])).toEqual({ left: 0.3, top: 0, right: 0.6, bottom: 1 });
  });
  it("is the whole image when nothing's known", () => {
    expect(around([])).toEqual(WHOLE);
    expect(around([null, null])).toEqual(WHOLE);
  });
});

describe("fit", () => {
  it("leaves an emote with no margins as it was: by its longer side, from the middle", () => {
    expect(fit(WHOLE, 128, 128, 64)).toEqual({ scale: 0.5, x: 0.5, y: 0.5 });
    expect(fit(WHOLE, 384, 128, 64).scale).toBeCloseTo(64 / 384);
  });
  it("fills the cell with what's drawn, off-centre or not, and no more", () => {
    const f = fit({ left: 0.5, top: 0.25, right: 1, bottom: 0.75 }, 100, 100, 60);
    expect(f).toEqual({ scale: 60 / 50, x: 0.75, y: 0.5 });
    // Tall in a wide image: the taller side is what has to fit.
    expect(fit({ left: 0.4, top: 0, right: 0.6, bottom: 1 }, 300, 100, 60).scale).toBeCloseTo(0.6);
  });
  it("doesn't blow a speck up", () => {
    expect(fit({ left: 0.5, top: 0.5, right: 0.51, bottom: 0.51 }, 100, 100, 100).scale).toBe(3);
  });
});
