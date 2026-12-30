// Loads sprite packs from the server (/packs/<id>/pack.json and sheets)
// and slices sheets into animation frames.

import { Assets, Rectangle, Texture } from "pixi.js";
import { HAT_ROOM, hatSheet, wearing } from "./hats";

export interface AnimationSpec {
  row: number;
  frames: number;
  fps: number;
  loop?: boolean;
}

export interface Manifest {
  name: string;
  frame: { width: number; height: number };
  anchor: { x: number; y: number };
  animations: Record<string, AnimationSpec>;
  avatars: { id: string; name: string; sheet: string; scale?: number }[];
}

export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** withHatRoom is a pack whose frames have room for a hat. */
export function withHatRoom(m: Manifest): Manifest {
  return { ...m, frame: { ...m.frame, height: m.frame.height + HAT_ROOM }, anchor: { ...m.anchor, y: m.anchor.y + HAT_ROOM } };
}

/** frameRects lists each animation's frames as rectangles on a sheet. */
export function frameRects(m: Manifest): Record<string, Rect[]> {
  const out: Record<string, Rect[]> = {};
  const { width, height } = m.frame;
  for (const [name, a] of Object.entries(m.animations)) {
    out[name] = Array.from({ length: a.frames }, (_, i) => ({ x: i * width, y: a.row * height, width, height }));
  }
  return out;
}

/** A sprite ready to draw: its frames per animation, and the pack's layout. */
export interface Sheet {
  manifest: Manifest;
  frames: Record<string, Texture[]>;
  /** art pixels from the anchor up to the top of the idle pose */
  height: number;
  /** how big it's drawn, times everyone else */
  scale: number;
}

/**
 * opaqueTop is the first row in rect with a pixel that isn't fully
 * transparent, or rect.y + rect.height when there's none. data is RGBA,
 * width pixels wide.
 */
export function opaqueTop(data: Uint8ClampedArray, width: number, rect: Rect): number {
  for (let y = rect.y; y < rect.y + rect.height; y++) {
    for (let x = rect.x; x < rect.x + rect.width; x++) {
      if (data[(y * width + x) * 4 + 3]! > 0) return y;
    }
  }
  return rect.y + rect.height;
}

/** artHeight measures the idle pose so name tags sit on the art, not the frame. */
function artHeight(source: CanvasImageSource, w: number, h: number, m: Manifest, idle: Rect | undefined): number {
  if (!idle) return m.anchor.y;
  try {
    const c = document.createElement("canvas");
    c.width = w;
    c.height = h;
    const ctx = c.getContext("2d", { willReadFrequently: true });
    if (!ctx) return m.anchor.y;
    ctx.drawImage(source, 0, 0);
    const top = opaqueTop(ctx.getImageData(0, 0, w, h).data, w, idle);
    return Math.max(1, idle.y + m.anchor.y - top);
  } catch {
    return m.anchor.y;
  }
}

/**
 * packsURL is where the packs are for a page at href. It's absolute because
 * PixiJS resolves a relative sheet URL against the page's path as if it were a
 * folder, so on /overlay "./packs" would become /overlay/packs.
 */
export function packsURL(href: string): string {
  return new URL("packs", href).href;
}

/**
 * Packs fetches and caches packs and sheets. get() returns null until a
 * sheet is ready, and starts loading it on the first call.
 */
export class Packs {
  private manifests = new Map<string, Promise<Manifest | null>>();
  private sheets = new Map<string, Sheet | null>();
  private loading = new Set<string>();

  constructor(private readonly base = "./packs") {}

  get(pack: string, sprite: string): Sheet | null {
    const key = `${pack}/${sprite}`;
    const ready = this.sheets.get(key);
    if (ready !== undefined) return ready;
    if (!this.loading.has(key)) {
      this.loading.add(key);
      void this.load(pack, sprite).then((s) => {
        this.sheets.set(key, s);
        this.loading.delete(key);
      });
    }
    return null;
  }

  private manifest(pack: string): Promise<Manifest | null> {
    let m = this.manifests.get(pack);
    if (!m) {
      m = fetch(`${this.base}/${encodeURIComponent(pack)}/pack.json`)
        .then((r) => (r.ok ? (r.json() as Promise<Manifest>) : null))
        .catch(() => null);
      this.manifests.set(pack, m);
    }
    return m;
  }

  private async load(pack: string, sprite: string): Promise<Sheet | null> {
    let m = await this.manifest(pack);
    let packID = pack;
    if (!m) {
      // An unknown pack draws from the default rather than not at all.
      packID = "default";
      m = await this.manifest(packID);
      if (!m) return null;
    }
    const { id, hat } = wearing(sprite);
    const found = m.avatars.find((a) => a.id === id);
    const avatar = found ?? m.avatars[0];
    if (!avatar) return null;
    let file = avatar.sheet;
    if (found && hat) {
      file = hatSheet(file, hat);
      m = withHatRoom(m);
    }
    try {
      const tex = await Assets.load<Texture>(`${this.base}/${encodeURIComponent(packID)}/${file}`);
      tex.source.scaleMode = "nearest";
      const frames: Record<string, Texture[]> = {};
      const rects = frameRects(m);
      for (const [name, list] of Object.entries(rects)) {
        frames[name] = list.map((r) => new Texture({ source: tex.source, frame: new Rectangle(r.x, r.y, r.width, r.height) }));
      }
      const height = artHeight(tex.source.resource as CanvasImageSource, tex.source.width, tex.source.height, m, rects.idle?.[0]);
      return { manifest: m, frames, height, scale: avatar.scale ?? 1 };
    } catch {
      return null;
    }
  }
}
