import { describe, expect, it } from "vitest";
import { stageOptions } from "./stage";

describe("stageOptions", () => {
  const target = {} as Window;
  const opts = stageOptions(target);

  it("has a transparent background", () => {
    expect(opts.backgroundAlpha).toBe(0);
  });

  it("keeps pixel art crisp", () => {
    expect(opts.antialias).toBe(false);
    expect(opts.roundPixels).toBe(true);
  });

  it("resizes to the given target", () => {
    expect(opts.resizeTo).toBe(target);
  });
});
