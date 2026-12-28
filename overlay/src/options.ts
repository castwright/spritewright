/** What the overlay's URL can set: ?scale=3&ground=40&names=0&bubbles=0&fps=20&stats=1 */
export interface Options {
  scale: number; // sprite pixels per art pixel
  ground: number; // the ground line, in pixels up from the bottom
  names: boolean;
  bubbles: boolean;
  fps: number; // the most frames a second to draw; 0 is as many as the browser offers
  stats: boolean; // frame rate and avatar count in the corner
}

/** fps is 0 unless the URL has one. Under 10, a frame is longer than FixedStep will catch up on. */
function fps(q: URLSearchParams): number {
  const v = Number(q.get("fps") || 0);
  return Number.isFinite(v) && v > 0 ? Math.min(60, Math.max(10, v)) : 0;
}

/** on is for options that are off unless asked for. */
function on(q: URLSearchParams, key: string): boolean {
  return ["1", "true", "on", "yes"].includes((q.get(key) ?? "").toLowerCase());
}

export function readOptions(search: string): Options {
  const q = new URLSearchParams(search);
  const num = (key: string, def: number, lo: number, hi: number) => {
    const v = Number(q.get(key));
    return q.has(key) && Number.isFinite(v) ? Math.min(hi, Math.max(lo, Math.round(v))) : def;
  };
  const flag = (key: string) => isOn(q, key);
  return {
    scale: num("scale", 3, 1, 10),
    ground: num("ground", 8, 0, 2000),
    names: flag("names"),
    bubbles: flag("bubbles"),
    fps: fps(q),
    stats: on(q, "stats"),
  };
}

/** isOn reads a flag that's on unless the URL says otherwise. */
function isOn(q: URLSearchParams, key: string): boolean {
  return !["0", "false", "off", "no"].includes((q.get(key) ?? "").toLowerCase());
}

/** What the /emotes URL can set: ?scale=1.5 makes every emote half as big again, ?animate=0 keeps them still; ?fps=20 and ?stats=1 as above. */
export function readEmoteOptions(search: string): { scale: number; animate: boolean; fps: number; stats: boolean } {
  const q = new URLSearchParams(search);
  const v = Number(q.get("scale") || 1);
  return { scale: Number.isFinite(v) ? Math.min(4, Math.max(0.25, v)) : 1, animate: isOn(q, "animate"), fps: fps(q), stats: on(q, "stats") };
}
