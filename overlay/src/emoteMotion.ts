/**
 * The animations of the emotes in play, decoded once each and shared by
 * everything that throws them. Generic so tests don't need PixiJS or a
 * browser.
 */

export interface MotionLimits {
  kept: number; // emotes remembered, the ones that turned out to be still included
  bytes: number; // decoded, all emotes together, ones still decoding included
  loads: number; // at once
  loadTime: number; // ms before a load is given up on
}

/** What a loader is given to work with. */
export interface MotionJob<T> {
  signal: AbortSignal;
  /** reserve makes room for the decoded frames, or says there isn't any. */
  reserve(bytes: number): boolean;
  /** keep hands over the next frame. The cache destroys it, whatever happens to the load. */
  keep(frame: T, ms: number): void;
}

/**
 * Loads one emote's frames. False means it'll never animate, which is
 * remembered; throwing means it might next time.
 */
export type MotionLoader<T> = (url: string, size: { width: number; height: number }, job: MotionJob<T>) => Promise<boolean>;

/** One emote's animation: nothing to show until every frame's in. */
export class Motion<T> {
  users = 0;
  bytes = 0;
  state: "queued" | "loading" | "ready" | "still" | "gone" = "queued";
  readonly frames: T[] = [];
  readonly ends: number[] = []; // when each frame ends, ms from the start
  readonly abort = new AbortController();
  private started: number | null = null;

  constructor(
    readonly url: string,
    readonly size: { width: number; height: number },
  ) {}

  /** frame is the picture to draw at now, or null to draw the still one. */
  frame(now: number): T | null {
    if (this.state !== "ready") return null;
    this.started ??= now;
    return this.frames[frameAt(this.ends, now - this.started)] ?? null;
  }
}

/** frameAt is which frame shows t ms in, looping. ends is when each one ends. */
export function frameAt(ends: readonly number[], t: number): number {
  const total = ends[ends.length - 1] ?? 0;
  if (total <= 0) return 0;
  t = ((t % total) + total) % total;
  let lo = 0;
  let hi = ends.length - 1;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (t < ends[mid]!) hi = mid;
    else lo = mid + 1;
  }
  return lo;
}

export class EmoteMotions<T> {
  private readonly motions = new Map<string, Motion<T>>(); // least recently used first
  private queue: Motion<T>[] = [];
  private loading = 0;
  private bytes = 0;

  constructor(
    private readonly load: MotionLoader<T>,
    private readonly destroy: (frame: T) => void,
    private readonly limits: MotionLimits,
  ) {}

  /** hold gets an emote's animation and starts loading it. Until release, its frames stay. */
  hold(url: string, size: { width: number; height: number }): Motion<T> {
    let m = this.motions.get(url);
    if (!m) {
      m = new Motion<T>(url, size);
      this.queue.push(m);
    }
    m.users++;
    this.touch(m);
    this.evict(this.motions.size - this.limits.kept, 0);
    this.next();
    return m;
  }

  release(m: Motion<T>): void {
    m.users--;
    if (this.motions.get(m.url) === m) this.touch(m);
  }

  /**
   * drop stops and destroys animations, held or not; with no list, all of
   * them. Nothing may be drawing them by then.
   */
  drop(urls?: string[]): void {
    for (const url of urls ?? [...this.motions.keys()]) {
      const m = this.motions.get(url);
      if (m) this.forget(m);
    }
  }

  private touch(m: Motion<T>): void {
    this.motions.delete(m.url);
    this.motions.set(m.url, m);
  }

  private forget(m: Motion<T>): void {
    if (this.motions.get(m.url) === m) this.motions.delete(m.url);
    this.queue = this.queue.filter((q) => q !== m);
    m.state = "gone";
    m.abort.abort();
    this.empty(m);
  }

  private empty(m: Motion<T>): void {
    for (const f of m.frames) this.destroy(f);
    m.frames.length = m.ends.length = 0;
    this.bytes -= m.bytes;
    m.bytes = 0;
  }

  /** evict forgets the oldest emotes nobody holds until it's freed that much, or does nothing if it can't free the bytes. */
  private evict(count: number, bytes: number): boolean {
    const idle = [...this.motions.values()].filter((m) => m.users <= 0 && m.state !== "loading");
    if (idle.reduce((sum, m) => sum + m.bytes, 0) < bytes) return false;
    for (const m of idle) {
      if (count <= 0 && bytes <= 0) break;
      count--;
      bytes -= m.bytes;
      this.forget(m);
    }
    return true;
  }

  private next(): void {
    while (this.loading < this.limits.loads) {
      const m = this.queue.shift();
      if (!m) return;
      // Its effect ended while it waited its turn.
      if (m.users <= 0) this.forget(m);
      else void this.run(m);
    }
  }

  private async run(m: Motion<T>): Promise<void> {
    this.loading++;
    m.state = "loading";
    // Read through a call: a drop changes it during the await.
    const gone = () => m.state === "gone";
    const timer = setTimeout(() => m.abort.abort(), this.limits.loadTime);
    try {
      const animated = await this.load(m.url, m.size, {
        signal: m.abort.signal,
        reserve: (bytes) => {
          if (gone() || !this.evict(0, this.bytes + bytes - this.limits.bytes)) return false;
          this.bytes += bytes;
          m.bytes += bytes;
          return true;
        },
        keep: (frame, ms) => {
          if (gone()) return this.destroy(frame);
          m.frames.push(frame);
          m.ends.push((m.ends[m.ends.length - 1] ?? 0) + ms);
        },
      });
      if (!gone()) {
        m.state = animated ? "ready" : "still";
        if (!animated) this.empty(m);
      }
    } catch {
      if (!gone()) this.forget(m);
    } finally {
      clearTimeout(timer);
      this.loading--;
      this.next();
    }
  }
}
