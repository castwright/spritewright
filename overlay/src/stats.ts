// What ?stats=1 shows, worked out from when each frame was drawn. No DOM
// here, so it's tested in Node; statsBox.ts puts it on screen.

/** Frames per second are counted over this long. */
const FPS_WINDOW = 1000;
/** The slowest frame is the slowest of this long. */
const SLOWEST_WINDOW = 5000;

export interface Stats {
  fps: number;
  slowest: number; // ms, the longest gap between two frames lately
  count: number; // avatars or emotes drawn
}

/** FrameTimes keeps the last few seconds of frames. Times are ms. */
export class FrameTimes {
  private frames: { at: number; took: number }[] = [];
  private last: number | null = null;
  private since = 0; // when it started counting

  /** frame notes one drawn at now. It runs every frame, so it only appends. */
  frame(now: number): void {
    if (this.last === null) this.since = now;
    else this.frames.push({ at: now, took: now - this.last });
    this.last = now;
  }

  /** reset forgets everything: a page that was hidden wasn't slow, it was off. */
  reset(): void {
    this.frames = [];
    this.last = null;
  }

  read(now: number): Omit<Stats, "count"> {
    this.frames = this.frames.filter((f) => f.at > now - SLOWEST_WINDOW);
    let n = 0;
    let slowest = 0;
    for (const f of this.frames) {
      if (f.at > now - FPS_WINDOW) n++;
      slowest = Math.max(slowest, f.took);
    }
    // In its first second there's less than a second to count over.
    const over = this.last === null ? 0 : Math.min(FPS_WINDOW, now - this.since);
    return { fps: over > 0 ? (n * 1000) / over : 0, slowest };
  }
}

export function statsText(s: Stats, noun: string): string {
  return `${Math.round(s.fps)} fps · slowest ${s.slowest.toFixed(1)} ms · ${s.count} ${noun}`;
}
