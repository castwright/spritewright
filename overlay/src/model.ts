// The scene as plain data: commands from the server change it, step() moves
// it on. No PixiJS here, so it's tested without a browser; view.ts draws it.

import type { Avatar, AvatarState, Command, Part } from "./wire";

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
  x: number; // stage units
  targetX: number;
  speed: number; // stage units per second
  facing: 1 | -1;
  state: AvatarState;
  action: string | null; // a one-off animation playing over the state (attack)
  actionUntil: number;
  bubble: Bubble | null;
  leaving: number | null; // scene time the fade-out started
}

export interface Scene {
  time: number; // ms since the scene started, advanced by step()
  avatars: Map<string, AvatarModel>;
}

/** How long a despawning avatar fades. */
export const FADE_MS = 400;
/** How long a one-off action plays when the pack doesn't say. */
export const ACTION_MS = 400;

export function newScene(): Scene {
  return { time: 0, avatars: new Map() };
}

function fromWire(a: Avatar): AvatarModel {
  return {
    id: a.id,
    name: a.name,
    color: a.color,
    pack: a.pack,
    sprite: a.sprite,
    x: a.x,
    targetX: a.x,
    speed: 0,
    facing: a.facing === -1 ? -1 : 1,
    state: a.state,
    action: null,
    actionUntil: 0,
    bubble: null,
    leaving: null,
  };
}

/** apply changes the scene for one command. */
export function apply(scene: Scene, cmd: Command): void {
  switch (cmd.type) {
    case "snapshot":
      scene.avatars.clear();
      for (const a of cmd.avatars ?? []) scene.avatars.set(a.id, fromWire(a));
      return;
    case "spawn":
      scene.avatars.set(cmd.avatar.id, fromWire(cmd.avatar));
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
      a.state = cmd.state;
      if (cmd.state === "walk" && cmd.x !== undefined) {
        a.targetX = cmd.x;
        a.speed = cmd.speed ?? 60;
        if (cmd.x !== a.x) a.facing = cmd.x < a.x ? -1 : 1;
      } else {
        // Standing, jumping or falling happen where it is; the server's x
        // is where it thinks that is, and it's right once a walk is done.
        if (cmd.x !== undefined && cmd.state === "idle") a.x = cmd.x;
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
      a.actionUntil = scene.time + ACTION_MS;
      return;
    case "effect":
      return; // stream event effects arrive with #10
    case "update":
      a.name = cmd.avatar.name;
      a.color = cmd.avatar.color;
      a.pack = cmd.avatar.pack;
      a.sprite = cmd.avatar.sprite;
      a.facing = cmd.avatar.facing === -1 ? -1 : 1;
      return;
  }
}

/** step moves the scene on by one fixed step. */
export function step(scene: Scene, dt: number = STEP_MS): void {
  scene.time += dt;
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

/** The animation to play for an avatar, before fallbacks. */
export function animationFor(a: AvatarModel): string {
  return a.action ?? a.state;
}

/** Fallbacks when a pack lacks an animation, per docs/sprite-packs.md. */
export function resolveAnimation(name: string, has: (n: string) => boolean): string {
  const chain: Record<string, string[]> = {
    fall: ["fall", "jump", "idle"],
    jump: ["jump", "idle"],
    attack: ["attack", "idle"],
    walk: ["walk", "idle"],
    idle: ["idle"],
  };
  for (const n of chain[name] ?? [name, "idle"]) if (has(n)) return n;
  return "idle";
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
