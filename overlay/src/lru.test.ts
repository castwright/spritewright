import { expect, it } from "vitest";
import { LRU } from "./lru";

it("forgets what was used longest ago", () => {
  const m = new LRU<string, number>(2);
  m.set("a", 1);
  m.set("b", 2);
  expect(m.get("a")).toBe(1); // so b is now the oldest
  m.set("c", 3);
  expect([m.get("a"), m.get("b"), m.get("c")]).toEqual([1, undefined, 3]);
  m.set("a", 4); // replacing isn't growing
  expect([m.get("a"), m.get("c")]).toEqual([4, 3]);
  m.delete("a");
  expect(m.get("a")).toBeUndefined();
});
