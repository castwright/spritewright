// The parts of the viewer panel that don't touch the page, so they're tested
// in Node.

export interface Viewer {
  platform: string;
  id: string;
  name: string;
}

export interface Pack {
  id: string;
  name: string;
  frame: { width: number; height: number };
  idle: { row: number; frames: number; fps: number };
  avatars: { id: string; name: string; sheet: string; hat?: boolean }[];
}

export interface State {
  you: { name: string; pack: string; sprite: string; color: string; on_screen: boolean; hero: boolean; saved?: boolean };
  commands: { id: string; cooldown: number }[];
  packs: Pack[];
  colors: { name: string; value: string }[];
  hats?: { id: string; name: string }[]; // a Spritewright before 0.26 has none
  people: { id: string; name: string }[];
  hero?: Pack; // only their hero, while it's online; a Spritewright before 0.28 has none
  viewers?: Viewer[]; // only on the streamer's own machine
  as?: Viewer;
}

export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** key is a viewer the way the server spells them. */
export const key = (v: Viewer): string => `${v.platform}:${v.id}`;

/**
 * drawn is the part of a frame with anything in it. Some packs put a small
 * character in a big empty frame, and shown whole they'd be specks. An empty
 * frame comes back whole.
 */
export function drawn(rgba: Uint8ClampedArray, width: number, height: number): Box {
  let left = width;
  let top = height;
  let right = -1;
  let bottom = -1;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if (rgba[(y * width + x) * 4 + 3] === 0) continue;
      left = Math.min(left, x);
      right = Math.max(right, x);
      top = Math.min(top, y);
      bottom = y;
    }
  }
  if (right < 0) return { x: 0, y: 0, width, height };
  return { x: left, y: top, width: right - left + 1, height: bottom - top + 1 };
}

/** fit is where to draw box in a square, as big as it goes, standing on the bottom. */
export function fit(box: Box, side: number): Box {
  const k = side / Math.max(box.width, box.height);
  const width = box.width * k;
  const height = box.height * k;
  return { x: (side - width) / 2, y: side - height, width, height };
}

/** note is the line under the viewer's name. */
export function note(you: State["you"], hero?: Pack): string {
  if (you.hero && hero && you.on_screen) return "You're on screen as your Questwright hero.";
  if (you.hero && !hero) return "You're your Questwright hero right now. A new pick shows once they're offline.";
  if (you.on_screen) return "You're on screen.";
  return "You're not on screen yet. Pick something and you'll walk on.";
}

/** left says how long a code has until it runs out. */
export function left(until: number, now: number): string {
  const s = Math.max(0, Math.ceil((until - now) / 1000));
  return `It runs out in ${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}.`;
}

/** cooling is the seconds left before a command can be used again, 0 when it's ready. */
export function cooling(used: number | undefined, cooldown: number, now: number): number {
  if (used === undefined) return 0;
  return Math.max(0, Math.ceil(cooldown - (now - used) / 1000));
}
