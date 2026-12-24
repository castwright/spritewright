/** What the overlay's URL can set: ?scale=3&ground=40&names=0&bubbles=0&stats=1 */
export interface Options {
  scale: number; // sprite pixels per art pixel
  ground: number; // the ground line, in pixels up from the bottom
  names: boolean;
  bubbles: boolean;
  stats: boolean; // frame rate and avatar count in the corner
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
  const flag = (key: string) => !["0", "false", "off", "no"].includes((q.get(key) ?? "").toLowerCase());
  return {
    scale: num("scale", 3, 1, 10),
    ground: num("ground", 8, 0, 2000),
    names: flag("names"),
    bubbles: flag("bubbles"),
    stats: on(q, "stats"),
  };
}

/** What the /emotes URL can set: ?scale=1.5 makes every emote half as big again; ?stats=1 as above. */
export function readEmoteOptions(search: string): { scale: number; stats: boolean } {
  const q = new URLSearchParams(search);
  const v = Number(q.get("scale") || 1);
  return { scale: Number.isFinite(v) ? Math.min(4, Math.max(0.25, v)) : 1, stats: on(q, "stats") };
}
