import { expect, it } from "vitest";
import { EmoteImages } from "./emoteImages";

const spare = ["heart", "star"];

it("throws what's loaded, and shapes until something has", () => {
  const e = new EmoteImages<string>();
  expect([0, 1, 2].map((n) => e.pick(n, spare))).toEqual(["heart", "star", "heart"]);
  e.add("u1", "one");
  e.add("u2", "two");
  expect([4, 5, 6].map((n) => e.pick(n, spare))).toEqual(["one", "two", "one"]);
});

it("keeps an emote's picture once it's been drawn", () => {
  const e = new EmoteImages<string>();
  const drawn = () => [0, 1, 2, 3].map((n) => e.pick(n, spare));
  expect(e.pick(0, spare)).toBe("heart");
  e.add("u1", "one");
  expect(drawn()).toEqual(["heart", "one", "one", "one"]);
  e.add("u2", "two");
  expect(drawn()).toEqual(["heart", "one", "one", "one"]);
  expect(e.pick(5, spare)).toBe("two");
  e.drop(["u1"]);
  expect(drawn()).toEqual(["heart", null, null, null]);
});

it("drops an image without moving the others", () => {
  const e = new EmoteImages<string>();
  e.add("u1", "one");
  e.add("u2", "two");
  e.drop(["u1", "elsewhere"]);
  expect([0, 1, 2].map((n) => e.pick(n, spare))).toEqual([null, "two", null]);
});

it("keeps out an image that loads after it was dropped", () => {
  const e = new EmoteImages<string>();
  e.drop(["u1"]);
  expect(e.add("u1", "one")).toBe(false);
  expect(e.pick(0, spare)).toBe("heart");
});

it("drops everything, shapes and late images too", () => {
  const e = new EmoteImages<string>();
  expect(e.add("u1", "one")).toBe(true);
  e.drop();
  expect(e.add("u2", "two")).toBe(false);
  expect([0, 1].map((n) => e.pick(n, spare))).toEqual([null, null]);
});
