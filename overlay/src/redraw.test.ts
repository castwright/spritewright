import { expect, test } from "vitest";
import { Redraw } from "./redraw";

test("the same frame again isn't drawn", () => {
  const r = new Redraw();
  expect(r.due(true, true, 0)).toBe(true);
  expect(r.due(false, true, 16)).toBe(false);
  expect(r.due(true, true, 32)).toBe(true);
});

test("something on screen is drawn once a second whatever happens", () => {
  const r = new Redraw();
  r.due(true, true, 0);
  expect(r.due(false, true, 999)).toBe(false);
  expect(r.due(false, true, 1000)).toBe(true);
  expect(r.due(false, true, 1016)).toBe(false);
});

test("an empty page is cleared once and then left alone", () => {
  const r = new Redraw();
  expect(r.due(false, false, 0)).toBe(false);
  r.due(true, true, 16);
  expect(r.due(false, false, 32)).toBe(true);
  expect(r.due(false, false, 60_000)).toBe(false);
});
