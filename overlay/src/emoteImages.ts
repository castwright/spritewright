/**
 * The images one effect throws, as they load. Generic so tests don't need
 * PixiJS.
 */
export class EmoteImages<T> {
  private readonly loaded: { url: string; image: T | null }[] = [];
  // What each number got. An emote keeps the picture it was first drawn with,
  // however many more load while it's in the air.
  private readonly picked = new Map<number, { image: T | null }>();
  private readonly dropped = new Set<string>();
  private cleared = false;

  /** add takes an image that's loaded, or says no if it's been dropped since. */
  add(url: string, image: T): boolean {
    if (this.cleared || this.dropped.has(url)) return false;
    this.loaded.push({ url, image });
    return true;
  }

  /** drop takes images out for good; with no list, the whole effect. */
  drop(urls?: string[]): void {
    if (!urls) this.cleared = true;
    for (const url of urls ?? []) {
      this.dropped.add(url);
      // Left as a gap: closing it up would swap every other emote mid-air.
      for (const l of this.loaded) if (l.url === url) l.image = null;
    }
  }

  /** pick is emote n's image, one of spare's when none have loaded, or null for one that's been dropped. */
  pick(n: number, spare: readonly T[]): T | null {
    if (this.cleared) return null;
    let p = this.picked.get(n);
    if (!p) {
      p = this.loaded.length > 0 ? this.loaded[n % this.loaded.length]! : { image: spare[n % spare.length] ?? null };
      this.picked.set(n, p);
    }
    return p.image;
  }
}
