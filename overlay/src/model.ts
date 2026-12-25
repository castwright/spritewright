// The scene as plain data: commands from the server change it, step() moves
// it on. No PixiJS here, so it's tested without a browser; view.ts draws it.

import type { Avatar, AvatarState, Command, EffectSpec, Part } from "./wire";

/** Positions from the server are in a stage this wide (wire.StageWidth). */
export const STAGE_WIDTH = 1920;

/** The update loop's fixed step. */
export const STEP_MS = 1000 / 60;

export interface Bubble {
  messageId: string;
  parts: Part[];
  expires: number; // scene time, ms
}

export interface AvatarModel {
  id: string;
  name: string;
  color: string;
  pack: string;
  sprite: string;
  level: number; // 0: no level on the name tag
  x: number; // stage units
  targetX: number;
  speed: number; // stage units per second
  facing: 1 | -1;
  state: AvatarState;
  since: number; // scene time the state started
  action: string | null; // a one-off animation playing over the state (attack)
  actionUntil: number;
  rising: number | null; // scene time it started getting up from a sit
  bubble: Bubble | null;
  leaving: number | null; // scene time the fade-out started
}

export interface Particle {
  avatar: string; // whose head it burst from; the view knows how tall they are
  stageX: number; // the avatar's stage x when it burst; particles don't follow it
  x: number; // screen px from there
  y: number; // screen px up from the ground (negative is up)
  vx: number;
  vy: number;
  gravity: number;
  color: string;
  shape: "square" | "circle";
  size: number;
  born: number;
  life: number;
}

export interface Scene {
  time: number; // ms since the scene started, advanced by step()
  avatars: Map<string, AvatarModel>;
  particles: Particle[];
  random: () => number; // Math.random outside tests
}

/** At most this many particles live at once; a burst past it is trimmed. */
export const MAX_PARTICLES = 1500;

/** How long a despawning avatar fades. */
export const FADE_MS = 400;
/** How long a one-off action plays when the pack doesn't say. */
export const ACTION_MS = 400;

export function newScene(random: () => number = Math.random): Scene {
  return { time: 0, avatars: new Map(), particles: [], random };
}

/** burst adds an effect's particles, rising from just above the avatar's head. */
export function burst(scene: Scene, a: AvatarModel, spec: EffectSpec): void {
  const room = MAX_PARTICLES - scene.particles.length;
  const n = Math.max(0, Math.min(spec.particles, room));
  const colors = spec.colors.length ? spec.colors : ["#ffffff"];
  for (let i = 0; i < n; i++) {
    // Upward cone, ±70° from straight up, at 50–100% of the speed.
    const angle = -Math.PI / 2 + (scene.random() - 0.5) * (Math.PI * 7) / 9;
    const speed = spec.speed * (0.5 + scene.random() * 0.5);
    scene.particles.push({
      stageX: a.x,
      avatar: a.id,
      x: (scene.random() - 0.5) * 16,
      y: 0, // the view puts 0 at the top of the avatar's head
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      gravity: spec.gravity,
      color: colors[Math.floor(scene.random() * colors.length)]!,
      shape: spec.shape === "circle" ? "circle" : "square",
      size: spec.size,
      born: scene.time,
      life: spec.life_ms,
    });
  }
}

function fromWire(a: Avatar, now: number): AvatarModel {
  return {
    id: a.id,
    name: a.name,
    color: a.color,
    pack: a.pack,
    sprite: a.sprite,
    level: a.level ?? 0,
    x: a.x,
    targetX: a.x,
    speed: 0,
    facing: a.facing === -1 ? -1 : 1,
    state: a.state,
    since: now,
    action: null,
    actionUntil: 0,
    rising: null,
    bubble: null,
    leaving: null,
  };
}

/** apply changes the scene for one command. */
export function apply(scene: Scene, cmd: Command): void {
  switch (cmd.type) {
    case "snapshot":
      scene.avatars.clear();
      for (const a of cmd.avatars ?? []) scene.avatars.set(a.id, fromWire(a, scene.time));
      return;
    case "spawn":
      scene.avatars.set(cmd.avatar.id, fromWire(cmd.avatar, scene.time));
      return;
    case "emotes": // the /emotes page's
    case "emotes_drop":
      return;
  }
  const a = scene.avatars.get(cmd.id);
  if (!a) return;
  switch (cmd.type) {
    case "despawn":
      a.leaving ??= scene.time;
      a.bubble = null;
      return;
    case "move":
      a.rising = a.state === "sit" && cmd.state === "idle" ? scene.time : null;
      a.state = cmd.state;
      a.since = scene.time;
      if (cmd.state === "walk" && cmd.x !== undefined) {
        a.targetX = cmd.x;
        a.speed = cmd.speed ?? 60;
        if (cmd.x !== a.x) a.facing = cmd.x < a.x ? -1 : 1;
      } else {
        // Everything else happens where it is; the server's x is where it
        // thinks that is. Mid-air isn't the time to correct it.
        if (cmd.x !== undefined && cmd.state !== "jump" && cmd.state !== "fall") a.x = cmd.x;
        a.targetX = a.x;
        a.speed = 0;
      }
      return;
    case "say":
      a.bubble = {
        messageId: cmd.message_id ?? "",
        parts: cmd.parts ?? [],
        expires: scene.time + (cmd.ttl_ms ?? 5000),
      };
      return;
    case "unsay":
      if (a.bubble && (!cmd.message_id || a.bubble.messageId === cmd.message_id)) a.bubble = null;
      return;
    case "act":
      a.action = cmd.name;
      a.rising = null;
      a.actionUntil = scene.time + ACTION_MS;
      return;
    case "effect":
      if (cmd.effect_spec) burst(scene, a, cmd.effect_spec);
      return;
    case "update":
      a.name = cmd.avatar.name;
      a.color = cmd.avatar.color;
      a.pack = cmd.avatar.pack;
      a.sprite = cmd.avatar.sprite;
      a.level = cmd.avatar.level ?? 0;
      a.facing = cmd.avatar.facing === -1 ? -1 : 1;
      return;
  }
}

/** step moves the scene on by one fixed step. */
export function step(scene: Scene, dt: number = STEP_MS): void {
  scene.time += dt;
  const s = dt / 1000;
  let keep = 0;
  for (const p of scene.particles) {
    if (scene.time - p.born >= p.life) continue;
    p.vy += p.gravity * s;
    p.x += p.vx * s;
    p.y += p.vy * s;
    scene.particles[keep++] = p;
  }
  scene.particles.length = keep;
  for (const [id, a] of scene.avatars) {
    if (a.leaving !== null && scene.time - a.leaving >= FADE_MS) {
      scene.avatars.delete(id);
      continue;
    }
    if (a.speed > 0 && a.x !== a.targetX) {
      const d = (a.speed * dt) / 1000;
      if (Math.abs(a.targetX - a.x) <= d) a.x = a.targetX;
      else a.x += Math.sign(a.targetX - a.x) * d;
    }
    if (a.bubble && scene.time >= a.bubble.expires) a.bubble = null;
    if (a.action && scene.time >= a.actionUntil) a.action = null;
  }
}

/**
 * FixedStep runs step() at a fixed rate whatever the frame rate: it keeps
 * the time not yet simulated and steps as many times as fit. It drops time
 * past maxSteps, so a stalled tab doesn't fast-forward in a burst.
 */
export class FixedStep {
  private acc = 0;
  constructor(
    private readonly fn: (dt: number) => void,
    private readonly dt = STEP_MS,
    private readonly maxSteps = 10,
  ) {}

  /** advance by elapsed ms; returns how many steps ran. */
  advance(elapsed: number): number {
    this.acc = Math.min(this.acc + elapsed, this.dt * this.maxSteps);
    let n = 0;
    while (this.acc >= this.dt) {
      this.fn(this.dt);
      this.acc -= this.dt;
      n++;
    }
    return n;
  }

  /** alpha is how far between steps the frame falls, for smoothing. */
  get alpha(): number {
    return this.acc / this.dt;
  }
}

/** What the name tag says. */
export function tagText(a: AvatarModel): string {
  return a.level > 0 ? `${a.name} · Lv ${a.level}` : a.name;
}

/**
 * The animation to play for an avatar at scene time t, before fallbacks.
 * standMs is how long the pack's stand animation is; 0 when it has none.
 */
export function animationFor(a: AvatarModel, t: number, standMs: number): string {
  if (a.action) return a.action;
  return a.rising !== null && t - a.rising < standMs ? "stand" : a.state;
}

/** Fallbacks when a pack lacks an animation, per docs/sprite-packs.md. */
export function resolveAnimation(name: string, has: (n: string) => boolean): string {
  const chain: Record<string, string[]> = {
    fall: ["fall", "jump", "idle"],
    jump: ["jump", "idle"],
    attack: ["attack", "idle"],
    walk: ["walk", "idle"],
    dance: ["dance", "walk", "idle"], // motion() does the rest
    sit: ["sit", "idle"],
    hug: ["hug", "idle"],
    idle: ["idle"],
  };
  for (const n of chain[name] ?? [name, "idle"]) if (has(n)) return n;
  return "idle";
}

/** How a sprite is moved about on top of its animation. */
export interface Motion {
  lift: number; // art pixels off the ground
  flip: 1 | -1; // -1 turns it around from the way it's facing
  lean: number; // radians, towards the way it's facing
  wide: number; // stretch
  tall: number;
}

const STILL: Motion = { lift: 0, flip: 1, lean: 0, wide: 1, tall: 1 };
const BEAT_MS = 400;
// How long the server spends on each half of a jump (internal/avatars).
const JUMP_MS = 500;
const FALL_MS = 400;
const JUMP_LIFT = 10;

/**
 * Jumping, dancing, sitting and hugging, from the art every pack has. t is
 * scene time, and since when the state started. drawn is whether the pack has
 * its own animation for the state, which needs no help.
 */
export function motion(state: AvatarState, t: number, drawn = false, since = 0): Motion {
  if (drawn) return STILL;
  const beat = Math.floor(t / BEAT_MS);
  const swing = Math.sin((Math.PI * (t % BEAT_MS)) / BEAT_MS); // 0 → 1 → 0 each beat
  const part = (ms: number) => Math.min(1, Math.max(0, (t - since) / ms));
  switch (state) {
    case "jump": // up, slowing to a stop at the top, where the fall starts
      return { ...STILL, lift: JUMP_LIFT * (1 - (1 - part(JUMP_MS)) ** 2) };
    case "fall":
      return { ...STILL, lift: JUMP_LIFT * (1 - part(FALL_MS) ** 2) };
    case "dance": // hop from side to side, turning around every other hop
      return { ...STILL, lift: 4 * swing, flip: beat % 4 < 2 ? 1 : -1, lean: (beat % 2 ? 0.15 : -0.15) * swing };
    case "sit":
      return { ...STILL, wide: 1.1, tall: 0.7 };
    case "hug":
      return { ...STILL, lean: 0.15 + 0.05 * swing };
    default:
      return STILL;
  }
}

/** toScreen maps a stage x to pixels on a canvas this wide. */
export function toScreen(x: number, width: number): number {
  return Math.round((x / STAGE_WIDTH) * width);
}

/** The opacity of an avatar fading out at scene time t. */
export function opacity(a: AvatarModel, t: number): number {
  if (a.leaving === null) return 1;
  return Math.max(0, 1 - (t - a.leaving) / FADE_MS);
}
