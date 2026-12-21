import { describe, expect, it } from "vitest";
import { int, lines, pairs } from "./settingsForm";

describe("settings form helpers", () => {
  it("lines trims, drops blanks and duplicates, and takes commas too", () => {
    expect(lines(" nightbot \n\nNightbot\nstreamelements, moobot ")).toEqual(["nightbot", "streamelements", "moobot"]);
  });
  it("pairs skips blank keys", () => {
    expect(pairs([["Hydrate", "jump"], ["  ", "coins"], [" Bonk ", "attack"]])).toEqual({ Hydrate: "jump", Bonk: "attack" });
  });
  it("int falls back on junk", () => {
    expect(int("12", 5)).toBe(12);
    expect(int("12.6", 5)).toBe(13);
    expect(int("", 5)).toBe(5);
    expect(int("abc", 5)).toBe(5);
  });
});
