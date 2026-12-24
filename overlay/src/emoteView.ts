// Draws flyers with PixiJS: one sprite each, reused from frame to frame.

import { Container, Graphics, Sprite, Texture, type Application } from "pixi.js";
import { STAGE_WIDTH, launch, pose, prune, type Flyer } from "./emoteModel";
import { EmoteImages } from "./emoteImages";
import { Ground } from "./emoteLand";
import type { EmoteMotions, Motion } from "./emoteMotion";
import { emoteTexture } from "./emoteTexture";
import type { EmoteBurst } from "./wire";

/** How long an effect waits for its images before starting without them. */
const LOAD_WAIT = 800;

/** An emote as it's thrown: its first frame, and the rest once they're decoded. */
interface Picture {
  still: Texture;
  motion?: Motion<Texture>;
}

interface Playing {
  images: EmoteImages<Picture>;
  motions: Motion<Texture>[]; // held until the effect's over
  launched: boolean; // its flyers are in the list, so none left means it's over
}

export class EmoteView {
  private flyers: Flyer[] = [];
  private readonly playing = new Map<EmoteBurst, Playing>();
  private readonly sprites: Sprite[] = [];
  private readonly layer = new Container();
  private readonly shapes: Picture[];
  private readonly ground: Ground;
  /** How many emotes the last frame drew. */
  drawn = 0;

  constructor(
    private readonly app: Application,
    private readonly motions: EmoteMotions<Texture> | null, // null: first frames only
    private readonly now: () => number = () => performance.now(),
  ) {
    app.stage.addChild(this.layer);
    this.shapes = drawShapes(app).map((still) => ({ still }));
    this.ground = new Ground(app.screen.height / this.scale);
  }

  private get scale(): number {
    return this.app.screen.width / STAGE_WIDTH;
  }

  /** play starts a burst once its emotes have loaded, or without the slow ones. */
  async play(burst: EmoteBurst): Promise<void> {
    const playing: Playing = { images: new EmoteImages(), motions: [], launched: false };
    this.playing.set(burst, playing);
    const loads = (burst.urls ?? []).map((u) => emoteTexture(u).then((t) => t && this.add(burst, playing, u, t)));
    await Promise.race([Promise.all(loads), new Promise((r) => setTimeout(r, LOAD_WAIT))]);
    const now = this.now();
    this.flyers = prune(this.flyers, now);
    launch(this.flyers, burst, now, this.app.screen.height / this.scale);
    playing.launched = true;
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
    this.sync(); // takes them off the sprites, so their frames can go
    this.motions?.drop(urls);
  }

  sync(): void {
    const now = this.now();
    const k = this.scale;
    // What a moderator removed goes for good, off the pile too, so what was
    // resting on it falls.
    // Only ones in the air yet: picking fixes an emote's picture.
    this.flyers = prune(this.flyers, now).filter((f) => f.born > now || this.playing.get(f.burst)?.images.pick(f.image, this.shapes) !== null);
    this.ground.height = this.app.screen.height / k;
    this.ground.update(this.flyers, now);
    let used = 0;
    for (const f of this.flyers) {
      const p = pose(f, now);
      if (!p) continue;
      const picture = this.playing.get(f.burst)?.images.pick(f.image, this.shapes);
      if (!picture) continue;
      const tex = picture.motion?.frame(now) ?? picture.still;
      f.tall ??= tex.height / Math.max(tex.width, tex.height, 1);
      const s = this.sprites[used] ?? this.addSprite();
      used++;
      if (s.texture !== tex) s.texture = tex;
      s.visible = true;
      s.position.set(p.x * k, p.y * k);
      s.rotation = p.angle;
      s.alpha = p.alpha;
      // By the longer side, so wide emotes keep their shape.
      s.scale.set((p.size * k) / Math.max(tex.width, tex.height, 1));
    }
    this.drawn = used;
    for (const s of this.sprites.slice(used)) {
      s.visible = false;
      s.texture = Texture.EMPTY; // or a spare sprite keeps an old emote in memory
    }
    // Last, when no sprite has their frames any more.
    const live = new Set(this.flyers.map((f) => f.burst));
    for (const [b, p] of this.playing) {
      if (!p.launched || live.has(b)) continue;
      this.playing.delete(b);
      for (const m of p.motions) this.motions?.release(m);
    }
  }

  /** How many emotes are in the air, waiting to go up, or on the pile. */
  get count(): number {
    return this.flyers.length;
  }

  /** How many emotes are resting on the pile. */
  get piled(): number {
    return this.ground.piled(this.flyers);
  }

  private addSprite(): Sprite {
    const s = new Sprite(Texture.EMPTY);
    s.anchor.set(0.5);
    this.sprites.push(s);
    this.layer.addChild(s);
    return s;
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
