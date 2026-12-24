import { describe, expect, it } from "vitest";
import { frameRects, opaqueTop, packsURL, type Manifest } from "./packs";

describe("frameRects", () => {
  it("lays frames left to right along each animation's row", () => {
    const m: Manifest = {
      name: "t",
      frame: { width: 32, height: 24 },
      anchor: { x: 16, y: 23 },
      animations: {
        idle: { row: 0, frames: 2, fps: 4 },
        walk: { row: 2, frames: 3, fps: 8 },
      },
      avatars: [],
    };
    const r = frameRects(m);
    expect(r.idle).toEqual([
      { x: 0, y: 0, width: 32, height: 24 },
      { x: 32, y: 0, width: 32, height: 24 },
    ]);
    expect(r.walk!.map((f) => [f.x, f.y])).toEqual([
      [0, 48],
      [32, 48],
      [64, 48],
    ]);
  });
});

describe("opaqueTop", () => {
  it("finds the first row with anything in it", () => {
    const w = 4;
    const data = new Uint8ClampedArray(w * 4 * 4); // 4x4, all clear
    const rect = { x: 0, y: 0, width: 4, height: 4 };
    expect(opaqueTop(data, w, rect)).toBe(4);
    data[(2 * w + 1) * 4 + 3] = 255; // (1,2) opaque
    expect(opaqueTop(data, w, rect)).toBe(2);
    expect(opaqueTop(data, w, { x: 2, y: 0, width: 2, height: 4 })).toBe(4); // not in this rect
  });
});

describe("packsURL", () => {
  it("is next to the page, whichever address the page has", () => {
    for (const href of [
      "http://127.0.0.1:3232/",
      "http://127.0.0.1:3232/?scale=4",
      "http://127.0.0.1:3232/overlay",
      "http://127.0.0.1:3232/overlay?scale=4&ground=40",
    ]) {
      expect(packsURL(href)).toBe("http://127.0.0.1:3232/packs");
    }
  });

  it("stays under a prefix a proxy puts the page behind", () => {
    expect(packsURL("https://example.test/spritewright/overlay")).toBe("https://example.test/spritewright/packs");
  });
});
