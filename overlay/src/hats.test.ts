import { describe, expect, it } from "vitest";
import { HAT_ROOM, hatSheet, wearing } from "./hats";
import { frameRects, withHatRoom, type Manifest } from "./packs";

describe("hats", () => {
  it("splits a sprite into the avatar and its hat", () => {
    expect(wearing("slime+crown")).toEqual({ id: "slime", hat: "crown" });
    expect(wearing("black-cat-blue")).toEqual({ id: "black-cat-blue", hat: "" });
  });

  it("finds the sheet the way the server names it", () => {
    expect(hatSheet("slime.png", "crown")).toBe("slime~~crown.png");
    expect(hatSheet("art/slime~orange.PNG", "top-hat")).toBe("art/slime~orange~~top-hat.PNG");
    expect(hatSheet("slime.png", "")).toBe("slime.png");
  });

  it("makes room at the top of every frame, and leaves the feet where they are", () => {
    const m: Manifest = { name: "t", frame: { width: 10, height: 20 }, anchor: { x: 5, y: 19 }, animations: { walk: { row: 1, frames: 1, fps: 1 } }, avatars: [] };
    const room = withHatRoom(m);
    expect(frameRects(room).walk).toEqual([{ x: 0, y: 20 + HAT_ROOM, width: 10, height: 20 + HAT_ROOM }]);
    expect(room.frame.height - room.anchor.y).toBe(m.frame.height - m.anchor.y);
    expect(m.frame.height).toBe(20);
  });
});
