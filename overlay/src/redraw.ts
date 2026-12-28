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

/** A frame can come this many ms early and still count, or timing jitter would skip it. */
const EARLY = 4;

/** Pace holds a page to a frame rate, for machines with better things to do. 0 is every frame there is. */
export class Pace {
  private readonly every: number;
  private next = -Infinity;

  constructor(fps: number) {
    this.every = fps > 0 ? 1000 / fps : 0;
  }

  /** due is whether this frame is one to use. */
  due(now: number): boolean {
    if (now < this.next - EARLY) return false;
    // Count from when it was due, not when it came, or the rate drifts low.
    // A page that's been stopped starts over, with nothing to catch up on.
    this.next = (now - this.next > this.every ? now : this.next) + this.every;
    return true;
  }
}
