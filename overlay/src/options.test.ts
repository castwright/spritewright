import { describe, expect, it } from "vitest";
import { readOptions } from "./options";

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
