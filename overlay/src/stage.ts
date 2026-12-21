import type { ApplicationOptions } from "pixi.js";

/**
 * Options for the overlay's PixiJS stage. Kept apart from main.ts so the
 * settings that make it an overlay are testable without a browser:
 * - transparent background, so OBS and Castwright composite it over the scene
 * - no antialiasing and rounded pixels, so pixel art stays crisp
 */
export function stageOptions(resizeTo: HTMLElement | Window): Partial<ApplicationOptions> {
  return {
    backgroundAlpha: 0,
    antialias: false,
    roundPixels: true,
    resolution: 1,
    resizeTo,
  };
}
