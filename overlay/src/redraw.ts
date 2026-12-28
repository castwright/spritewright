// Putting a frame out costs far more than working out what's in it: the browser
// has to composite it, and OBS or Castwright to copy it. So a frame that'd be
// the same as the last one isn't drawn.

/** With something on screen, it's drawn this often even so. PixiJS frees what hasn't been drawn for a minute, and a lost graphics context comes back blank. */
const AT_LEAST = 1000;

/** Redraw says which frames to draw. */
export class Redraw {
  private last = -Infinity;
  private showing = false; // whether the last frame had anything in it

  /** due is whether to draw now, given whether anything's changed and whether there's anything to show. */
  due(changed: boolean, showing: boolean, now: number): boolean {
    // Once more after the last thing's gone, or it stays on screen.
    const draw = changed || showing !== this.showing || (showing && now - this.last >= AT_LEAST);
    if (draw) {
      this.last = now;
      this.showing = showing;
    }
    return draw;
  }
}
