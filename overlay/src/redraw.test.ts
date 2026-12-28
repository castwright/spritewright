import { expect, test } from "vitest";
import { Pace, Redraw } from "./redraw";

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

/** used is how many frames Pace uses in 10 s of a page running at rate, each up to 2 ms off. */
function used(fps: number, rate: number): number {
  const pace = new Pace(fps);
  let n = 0;
  for (let i = 0; i < rate * 10; i++) {
    const jitter = ((i * 7) % 5) - 2;
    if (pace.due((i * 1000) / rate + jitter)) n++;
  }
  return n;
}

test("a page is held to its frame rate, whatever the browser runs at", () => {
  for (const rate of [30, 60, 144]) {
    expect(used(20, rate), `20 of ${rate}`).toBeGreaterThanOrEqual(199);
    expect(used(20, rate), `20 of ${rate}`).toBeLessThanOrEqual(201);
  }
});

test("a rate the browser only just makes, or doesn't, skips nothing", () => {
  expect(used(30, 30)).toBe(300);
  expect(used(60, 60)).toBe(600);
  expect(used(60, 30)).toBe(300);
  expect(used(0, 60)).toBe(600);
});

test("a page that was stopped starts at once and doesn't rush to catch up", () => {
  const pace = new Pace(20);
  pace.due(0);
  expect(pace.due(60_000)).toBe(true);
  expect(pace.due(60_016)).toBe(false);
  expect(pace.due(60_050)).toBe(true);
});
