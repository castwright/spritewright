// Draws the scene with PixiJS: one container per avatar holding its sprite,
// name tag and chat bubble. It only reads the model; model.ts decides what
// happens.

import { AnimatedSprite, Application, Container, Graphics, Sprite, Text, Texture } from "pixi.js";
import { animationFor, opacity, resolveAnimation, toScreen, type AvatarModel, type Bubble, type Scene } from "./model";
import type { Options } from "./options";
import type { Packs, Sheet } from "./packs";

const BUBBLE_MAX_WIDTH = 220;

// Emote textures by URL. Emote URLs have no file extension (Twitch's end in
// /1.0), so they're loaded as plain images rather than through Assets,
// which picks a loader by extension.
const emotes = new Map<string, Promise<Texture | null>>();

function emoteTexture(url: string): Promise<Texture | null> {
  let p = emotes.get(url);
  if (!p) {
    p = new Promise((resolve) => {
      const img = new Image();
      img.crossOrigin = "anonymous";
      img.onload = () => resolve(Texture.from(img));
      img.onerror = () => resolve(null);
      img.src = url;
    });
    emotes.set(url, p);
  }
  return p;
}
const FONT = "system-ui, -apple-system, 'Segoe UI', sans-serif";

class AvatarView extends Container {
  sheet: Sheet | null = null;
  look = "";
  sprite: AnimatedSprite | null = null;
  anim = "";
  readonly tag: Text;
  bubble: Container | null = null;
  bubbleFor: Bubble | null = null;

  constructor(model: AvatarModel, private readonly opts: Options) {
    super();
    this.tag = new Text({
      text: model.name,
      style: { fontFamily: FONT, fontSize: 14, fontWeight: "700", fill: model.color, stroke: { color: "#000000", width: 3 } },
    });
    this.tag.anchor.set(0.5, 1);
    this.tag.visible = opts.names;
    this.addChild(this.tag);
  }

  /** height of the art above the ground, in screen pixels */
  head(): number {
    if (!this.sheet) return 24 * this.opts.scale;
    return this.sheet.height * this.opts.scale;
  }

  update(model: AvatarModel, packs: Packs, sceneTime: number) {
    const look = `${model.pack}/${model.sprite}`;
    if (look !== this.look) {
      // A new look (!avatar): drop the old sprite and load the new one.
      this.look = look;
      this.sheet = null;
      this.anim = "";
      this.sprite?.destroy();
      this.sprite = null;
    }
    if (!this.sheet) {
      this.sheet = packs.get(model.pack, model.sprite);
      if (this.sheet) {
        const m = this.sheet.manifest;
        this.sprite = new AnimatedSprite(this.sheet.frames.idle ?? [Texture.EMPTY]);
        this.sprite.anchor.set(m.anchor.x / m.frame.width, m.anchor.y / m.frame.height);
        this.sprite.roundPixels = true;
        this.addChildAt(this.sprite, 0);
      }
    }
    if (this.sprite && this.sheet) {
      const frames = this.sheet.frames;
      const name = resolveAnimation(animationFor(model), (n) => (frames[n]?.length ?? 0) > 0);
      if (name !== this.anim) {
        const spec = this.sheet.manifest.animations[name]!;
        this.anim = name;
        this.sprite.textures = frames[name]!;
        this.sprite.animationSpeed = spec.fps / 60;
        this.sprite.loop = spec.loop ?? false;
        this.sprite.gotoAndPlay(0);
      }
      this.sprite.scale.set(model.facing * this.opts.scale, this.opts.scale);
    }
    if (this.tag.text !== model.name) this.tag.text = model.name;
    if (this.tag.style.fill !== model.color) this.tag.style.fill = model.color;
    this.tag.y = -this.head() - 2;
    this.alpha = opacity(model, sceneTime);
    this.syncBubble(model.bubble);
  }

  private syncBubble(b: Bubble | null) {
    if (b === this.bubbleFor) return;
    this.bubbleFor = b;
    this.bubble?.destroy({ children: true });
    this.bubble = null;
    if (!b || !this.opts.bubbles) return;
    this.bubble = drawBubble(b);
    this.bubble.y = this.tag.y - (this.opts.names ? this.tag.height + 4 : 0);
    this.addChild(this.bubble);
  }
}

/**
 * drawBubble lays out a message: its text as one word-wrapped Text (one
 * texture per bubble, not per word), and its emotes in a row under it.
 */
function drawBubble(b: Bubble): Container {
  const box = new Container();
  const pad = 6;
  const emoteSize = 20;
  const text = b.parts
    .filter((p) => p.type === "text")
    .map((p) => p.text ?? "")
    .join("")
    .trim();
  let w = 0;
  let h = 0;
  const body = new Container();
  if (text) {
    const t = new Text({
      text,
      style: { fontFamily: FONT, fontSize: 14, fill: "#111111", wordWrap: true, wordWrapWidth: BUBBLE_MAX_WIDTH, breakWords: true },
    });
    body.addChild(t);
    w = t.width;
    h = t.height;
  }
  const urls = b.parts.filter((p) => p.type === "emote" && p.url).map((p) => p.url!);
  if (urls.length) {
    const top = h ? h + 2 : 0;
    urls.forEach((url, i) => {
      const s = new Sprite(Texture.EMPTY);
      s.width = s.height = emoteSize;
      s.x = i * (emoteSize + 2);
      s.y = top;
      void emoteTexture(url).then((tex) => {
        if (tex && !s.destroyed) {
          s.texture = tex;
          s.width = s.height = emoteSize;
        }
      });
      body.addChild(s);
    });
    w = Math.max(w, urls.length * (emoteSize + 2) - 2);
    h = top + emoteSize;
  }
  const bw = Math.ceil(w) + pad * 2;
  const bh = Math.ceil(h) + pad * 2;
  const bg = new Graphics()
    .roundRect(-bw / 2, -bh, bw, bh, 6)
    .fill({ color: 0xffffff, alpha: 0.95 })
    .stroke({ color: 0x000000, width: 2 })
    .poly([-5, 0, 5, 0, 0, 6])
    .fill({ color: 0xffffff, alpha: 0.95 });
  body.x = -bw / 2 + pad;
  body.y = -bh + pad;
  box.addChild(bg, body);
  box.y = -6;
  return box;
}

export class View {
  private readonly views = new Map<string, AvatarView>();
  private readonly layer = new Container();
  private readonly sparks = new Graphics();

  constructor(
    private readonly app: Application,
    private readonly packs: Packs,
    private readonly opts: Options,
  ) {
    app.stage.addChild(this.layer, this.sparks);
    this.layer.sortableChildren = true;
  }

  sync(scene: Scene) {
    const width = this.app.screen.width;
    const groundY = this.app.screen.height - this.opts.ground;
    for (const [id, v] of this.views) {
      if (!scene.avatars.has(id)) {
        v.destroy({ children: true });
        this.views.delete(id);
      }
    }
    for (const a of scene.avatars.values()) {
      let v = this.views.get(a.id);
      if (!v) {
        v = new AvatarView(a, this.opts);
        this.views.set(a.id, v);
        this.layer.addChild(v);
      }
      v.update(a, this.packs, scene.time);
      v.x = toScreen(a.x, width);
      v.y = groundY;
      v.zIndex = a.bubble ? 2 : a.leaving === null ? 1 : 0; // talkers on top
    }

    // Particles: one Graphics, redrawn each frame.
    const g = this.sparks.clear();
    const k = this.opts.scale / 2; // effect sizes and speeds are for scale 2
    for (const p of scene.particles) {
      const fade = 1 - (scene.time - p.born) / p.life;
      const head = this.views.get(p.avatar)?.head() ?? 24 * this.opts.scale;
      const x = toScreen(p.stageX, width) + p.x * k;
      const y = groundY - head + p.y * k;
      const size = p.size * k;
      if (p.shape === "circle") g.circle(x, y, size / 2);
      else g.rect(x - size / 2, y - size / 2, size, size);
      g.fill({ color: p.color, alpha: Math.max(0, Math.min(1, fade * 1.5)) });
    }
  }

  get count(): number {
    return this.views.size;
  }
}
