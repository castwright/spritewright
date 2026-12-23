/**
 * The images one effect throws, as they load. Generic so tests don't need
 * PixiJS.
 */
export class EmoteImages<T> {
  private readonly loaded: { url: string; image: T | null }[] = [];
  private readonly dropped = new Set<string>();
  private cleared = false;

  /** add takes an image that's loaded, unless it's been dropped since. */
  add(url: string, image: T): void {
    if (!this.dropped.has(url)) this.loaded.push({ url, image });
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
    if (this.loaded.length === 0) return spare[n % spare.length] ?? null;
    return this.loaded[n % this.loaded.length]!.image;
  }
}
