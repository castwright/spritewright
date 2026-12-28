// Draws flyers with PixiJS: one sprite each, reused from frame to frame.

import { Container, Graphics, Sprite, Texture, type Application } from "pixi.js";
import { STAGE_WIDTH, launch, pose, prune, remove, type Flyer } from "./emoteModel";
import { WHOLE, around, drawnBox, fit, type Box } from "./emoteBox";
import { EmoteImages } from "./emoteImages";
import type { EmoteMotions, Motion } from "./emoteMotion";
import { emoteTexture } from "./emoteTexture";
import type { EmoteBurst } from "./wire";

/** How long an effect waits for its images before starting without them. */
const LOAD_WAIT = 800;

/** An emote as it's thrown: its first frame, and the rest once they're decoded. */
interface Picture {
  still: Texture;
  motion?: Motion<Texture>;
  box?: Box; // the part of still that's drawn, once a word's needed it
  allBox?: Box; // and of every frame
}

interface Playing {
  images: EmoteImages<Picture>;
  motions: Motion<Texture>[]; // held until the effect's over
  thrown: boolean;
}

export class EmoteView {
  private flyers: Flyer[] = [];
  private readonly playing = new Map<EmoteBurst, Playing>();
  private readonly sprites: Sprite[] = [];
  private readonly layer = new Container();
  private readonly shapes: Picture[];
  /** How many emotes the last frame drew. */
  drawn = 0;

  constructor(
    private readonly app: Application,
    private readonly motions: EmoteMotions<Texture> | null, // null: first frames only
    private readonly now: () => number = () => performance.now(),
  ) {
    app.stage.addChild(this.layer);
    this.shapes = drawShapes(app).map((still) => ({ still }));
  }

  /** The canvas's height, in the model's units. */
  private get height(): number {
    return this.app.screen.height / this.scale;
  }

  private get scale(): number {
    return this.app.screen.width / STAGE_WIDTH;
  }

  /** play starts a burst once its emotes have loaded, or without the slow ones. */
  async play(burst: EmoteBurst): Promise<void> {
    const playing: Playing = { images: new EmoteImages(), motions: [], thrown: false };
    this.playing.set(burst, playing);
    const loads = (burst.urls ?? []).map((u) => emoteTexture(u).then((t) => t && this.add(burst, playing, u, t)));
    await Promise.race([Promise.all(loads), new Promise((r) => setTimeout(r, LOAD_WAIT))]);
    const now = this.now();
    this.flyers = prune(this.flyers, now);
    launch(this.flyers, burst, now, this.height);
    playing.thrown = true;
    this.sync(); // clears out what's over, even if the page is hidden and nothing's drawing
  }

  private add(burst: EmoteBurst, playing: Playing, url: string, still: Texture): void {
    const picture: Picture = { still };
    if (!playing.images.add(url, picture) || !this.motions) return;
    if (this.playing.get(burst) !== playing) return; // over before this one loaded
    picture.motion = this.motions.hold(url, { width: still.width, height: still.height });
    playing.motions.push(picture.motion);
  }

  /** drop takes images out of whatever's playing; with no list, everything. */
  drop(urls?: string[]): void {
    for (const { images } of this.playing.values()) images.drop(urls);
    const gone = (f: Flyer) => this.picture(f) === null;
    this.flyers = remove(this.flyers, gone, this.now(), this.height);
    this.sync(); // takes them off the sprites, so their frames can go
    this.motions?.drop(urls);
  }

  private picture(f: Flyer): Picture | null {
    return this.playing.get(f.burst)?.images.pick(f.image, this.shapes) ?? null;
  }

  sync(): void {
    const now = this.now();
    const k = this.scale;
    this.flyers = prune(this.flyers, now);
    let used = 0;
    for (const f of this.flyers) {
      const p = pose(f, now);
      if (!p) continue;
      const picture = this.picture(f);
      if (!picture) continue;
      const tex = picture.motion?.frame(now) ?? picture.still;
      const s = this.sprites[used] ?? this.addSprite();
      used++;
      if (s.texture !== tex) s.texture = tex;
      s.visible = true;
      s.position.set(p.x * k, p.y * k);
      s.rotation = p.angle;
      s.alpha = p.alpha;
      // By the longer side, so wide emotes keep their shape. In a word it's the
      // part that's drawn that has to fill the cell, or its letter has gaps.
      const fitted = fit(f.target ? drawnPart(picture) : WHOLE, tex.width, tex.height, p.size * k);
      s.anchor.set(fitted.x, fitted.y);
      s.scale.set(fitted.scale);
    }
    this.drawn = used;
    for (const s of this.sprites.slice(used)) {
      s.visible = false;
      s.texture = Texture.EMPTY; // or a spare sprite keeps an old emote in memory
    }
    // Last, when no sprite has their frames any more.
    const up = new Set(this.flyers.map((f) => f.burst));
    for (const [b, p] of this.playing) {
      if (!p.thrown || up.has(b)) continue;
      this.playing.delete(b);
      for (const m of p.motions) this.motions?.release(m);
    }
  }

  /** How many emotes are in the air, waiting to go up or lying about. */
  get count(): number {
    return this.flyers.length;
  }

  /** Whether there's an effect loading, playing or lying about. */
  get busy(): boolean {
    return this.playing.size > 0 || this.flyers.length > 0;
  }

  private addSprite(): Sprite {
    const s = new Sprite(Texture.EMPTY);
    this.sprites.push(s);
    this.layer.addChild(s);
    return s;
  }
}

/** drawnPart measures a picture once, and once more when its animation's in. One box for every frame, or it'd jitter. */
function drawnPart(p: Picture): Box {
  if (p.allBox) return p.allBox;
  p.box ??= around([measure(p.still)]);
  if (p.motion?.state !== "ready") return p.box;
  const { frames } = p.motion;
  const step = Math.max(1, Math.ceil(frames.length / MEASURED));
  p.allBox = around([p.still, ...frames.filter((_, i) => i % step === 0)].map(measure));
  return p.allBox;
}

const MEASURED = 16; // frames at most, evenly spread: each one's read back from the image
const SAMPLE = 48; // px on the longer side is plenty to find an edge by
let sampler: CanvasRenderingContext2D | null | undefined;

/** measure is the part of a texture that's drawn, or null when there's no telling. */
function measure(tex: Texture): Box | null {
  const image: unknown = tex.source.resource;
  if (!(image instanceof HTMLImageElement || image instanceof ImageBitmap)) return null;
  const k = Math.min(1, SAMPLE / Math.max(tex.width, tex.height, 1));
  const [w, h] = [Math.max(1, Math.round(tex.width * k)), Math.max(1, Math.round(tex.height * k))];
  if (sampler === undefined) {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = SAMPLE;
    sampler = canvas.getContext("2d", { willReadFrequently: true });
  }
  if (!sampler) return null;
  try {
    sampler.clearRect(0, 0, SAMPLE, SAMPLE);
    sampler.drawImage(image, 0, 0, w, h);
    return drawnBox(sampler.getImageData(0, 0, w, h).data, w, h);
  } catch {
    return null; // a closed or unreadable image: it's drawn whole, as before
  }
}

/** drawShapes makes what's thrown before chat has used an emote. */
function drawShapes(app: Application): Texture[] {
  const line = { color: 0xffffff, width: 6, join: "round" } as const;
  const heart = new Graphics().moveTo(64, 112).bezierCurveTo(-20, 56, 20, 0, 64, 36).bezierCurveTo(108, 0, 148, 56, 64, 112);
  return [
    heart.fill(0xff4f79).stroke(line),
    new Graphics().star(64, 64, 5, 58, 28).fill(0xffc93c).stroke(line),
    new Graphics().poly([64, 6, 112, 64, 64, 122, 16, 64]).fill(0x3cc8ff).stroke(line),
    new Graphics().circle(64, 64, 52).fill(0x9b6bff).stroke(line),
  ].map((g) => {
    const t = app.renderer.generateTexture({ target: g, antialias: true });
    g.destroy();
    return t;
  });
}
