import { describe, expect, it } from "vitest";
import { readEmoteOptions, readOptions } from "./options";

describe("readOptions", () => {
  it("has defaults", () => {
    expect(readOptions("")).toEqual({ scale: 3, ground: 8, names: true, bubbles: true });
  });
  it("reads and clamps values", () => {
    expect(readOptions("?scale=4&ground=120&names=0&bubbles=off")).toEqual({ scale: 4, ground: 120, names: false, bubbles: false });
    expect(readOptions("?scale=99&ground=-5").scale).toBe(10);
    expect(readOptions("?scale=99&ground=-5").ground).toBe(0);
    expect(readOptions("?scale=abc").scale).toBe(3);
  });
});

describe("readEmoteOptions", () => {
  it("reads a fractional scale, within limits", () => {
    expect(["", "?scale=1.5", "?scale=99", "?scale=0.01", "?scale=big"].map((q) => readEmoteOptions(q).scale)).toEqual([1, 1.5, 4, 0.25, 1]);
  });
  it("animates unless told not to", () => {
    expect(["", "?animate=1", "?animate=0", "?animate=off"].map((q) => readEmoteOptions(q).animate)).toEqual([true, true, false, false]);
  });
});
