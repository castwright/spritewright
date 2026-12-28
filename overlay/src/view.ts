// Draws the scene with PixiJS: one container per avatar holding its sprite,
// name tag and chat bubble. It only reads the model; model.ts decides what
// happens.

import { AnimatedSprite, Application, Container, Graphics, Sprite, Text, Texture } from "pixi.js";
import { emoteTexture } from "./emoteTexture";
import { animationFor, motion, opacity, resolveAnimation, tagText, toScreen, type AvatarModel, type Bubble, type Scene } from "./model";
import type { Options } from "./options";
import type { Packs, Sheet } from "./packs";

const BUBBLE_MAX_WIDTH = 220;

const FONT = "system-ui, -apple-system, 'Segoe UI', sans-serif";

class AvatarView extends Container {
  sheet: Sheet | null = null;
  look = "";
  sprite: AnimatedSprite | null = null;
  anim = "";
  private lift = 0; // screen pixels
  private tall = 1;
  readonly tag: Text;
  bubble: Container | null = null;
  bubbleFor: Bubble | null = null;
  private emotes = 0; // how many of the bubble's have loaded
  private was: unknown[] = [];

  constructor(model: AvatarModel, private readonly opts: Options) {
    super();
    this.tag = new Text({
      text: tagText(model),
      style: { fontFamily: FONT, fontSize: 14, fontWeight: "700", fill: model.color, stroke: { color: "#000000", width: 3 } },
    });
    this.tag.anchor.set(0.5, 1);
    this.tag.visible = opts.names;
    this.addChild(this.tag);
  }

  /** height of the art above the ground, in screen pixels */
  head(): number {
    if (!this.sheet) return 24 * this.opts.scale;
    return this.sheet.height * this.scaled() * this.tall;
  }

  /** scaled is how many screen pixels one of this avatar's art pixels takes. */
  private scaled(): number {
    return this.opts.scale * (this.sheet?.scale ?? 1);
  }

  /** update dresses and poses the avatar, and reports whether it looks any different for it. */
  update(model: AvatarModel, packs: Packs, sceneTime: number): boolean {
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
      const has = (n: string) => (frames[n]?.length ?? 0) > 0;
      const stand = this.sheet.manifest.animations.stand;
      const standMs = stand && has("stand") ? (stand.frames / stand.fps) * 1000 : 0;
      const name = resolveAnimation(animationFor(model, sceneTime, standMs), has);
      if (name !== this.anim) {
        const spec = this.sheet.manifest.animations[name]!;
        this.anim = name;
        this.sprite.textures = frames[name]!;
        this.sprite.animationSpeed = spec.fps / 60;
        this.sprite.loop = spec.loop ?? false;
        this.sprite.gotoAndPlay(0);
      }
      // A pack's jump art does the whole jump, so its fall needs no help either.
      const drawn = has(model.state === "fall" ? "jump" : model.state);
      const m = motion(model.state, sceneTime, drawn, model.since);
      const facing = model.facing * m.flip;
      this.lift = Math.round(m.lift * this.scaled());
      this.tall = m.tall;
      this.sprite.scale.set(facing * this.scaled() * m.wide, this.scaled() * m.tall);
      this.sprite.rotation = m.lean * facing;
      this.sprite.y = -this.lift;
    }
    const tag = tagText(model);
    if (this.tag.text !== tag) this.tag.text = tag;
    if (this.tag.style.fill !== model.color) this.tag.style.fill = model.color;
    this.tag.y = -this.head() - this.lift - 2;
    this.alpha = opacity(model, sceneTime);
    this.syncBubble(model.bubble);
    if (this.bubble) this.bubble.y = this.tag.y - (this.opts.names ? this.tag.height + 4 : 0);

    const s = this.sprite;
    const { bubble, emotes, tag: t } = this;
    // Everything above that shows. Leave something out and it's up to a second late.
    const now = [s?.textures, s?.currentFrame, s?.scale.x, s?.scale.y, s?.rotation, s?.y, t.text, t.style.fill, t.y, this.alpha, bubble, bubble?.y, emotes];
    const same = now.length === this.was.length && now.every((v, i) => v === this.was[i]);
    this.was = now;
    return !same;
  }

  private syncBubble(b: Bubble | null) {
    if (b === this.bubbleFor) return;
    this.bubbleFor = b;
    this.bubble?.destroy({ children: true });
    this.bubble = null;
    if (!b || !this.opts.bubbles) return;
    this.bubble = drawBubble(b, () => this.emotes++);
    this.addChild(this.bubble);
  }
}

/**
 * drawBubble lays out a message: its text as one word-wrapped Text (one
 * texture per bubble, not per word), and its emotes in a row under it. It
 * calls loaded as each emote comes in.
 */
function drawBubble(b: Bubble, loaded: () => void): Container {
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
          loaded();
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
  private sparking = false; // whether sparks has anything in it

  constructor(
    private readonly app: Application,
    private readonly packs: Packs,
    private readonly opts: Options,
  ) {
    app.stage.addChild(this.layer, this.sparks);
    this.layer.sortableChildren = true;
  }

  /** sync brings the stage up to date with scene, and reports whether it looks any different. */
  sync(scene: Scene): boolean {
    let changed = false;
    const width = this.app.screen.width;
    const groundY = this.app.screen.height - this.opts.ground;
    for (const [id, v] of this.views) {
      if (!scene.avatars.has(id)) {
        v.destroy({ children: true });
        this.views.delete(id);
        changed = true;
      }
    }
    for (const a of scene.avatars.values()) {
      let v = this.views.get(a.id);
      if (!v) {
        v = new AvatarView(a, this.opts);
        this.views.set(a.id, v);
        this.layer.addChild(v);
      }
      if (v.update(a, this.packs, scene.time)) changed = true;
      const x = toScreen(a.x, width);
      const z = a.bubble ? 2 : a.leaving === null ? 1 : 0; // talkers on top
      if (v.x !== x || v.y !== groundY || v.zIndex !== z) changed = true;
      v.position.set(x, groundY);
      v.zIndex = z;
    }

    // Particles: one Graphics, redrawn each frame there are any, and once after to clear it.
    if (!this.sparking && !scene.particles.length) return changed;
    this.sparking = scene.particles.length > 0;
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
    return true;
  }

  get count(): number {
    return this.views.size;
  }
}
