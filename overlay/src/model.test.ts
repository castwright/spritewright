import { describe, expect, it } from "vitest";
import {
  ACTION_MS,
  FADE_MS,
  FixedStep,
  STEP_MS,
  animationFor,
  apply,
  motion,
  newScene,
  opacity,
  resolveAnimation,
  step,
  tagText,
  toScreen,
  type Scene,
} from "./model";
import type { Avatar, Command } from "./wire";

const slime = (id: string, x: number): Avatar => ({
  id,
  name: id.split(":")[1]!,
  color: "#1E90FF",
  pack: "default",
  sprite: "slime",
  x,
  facing: 1,
  state: "idle",
});

function run(scene: Scene, ms: number) {
  for (let t = 0; t < ms; t += STEP_MS) step(scene);
}

describe("apply", () => {
  it("a snapshot replaces the scene", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:old", 10) });
    apply(s, { type: "snapshot", avatars: [slime("twitch:a", 100), slime("twitch:b", 200)] });
    expect([...s.avatars.keys()]).toEqual(["twitch:a", "twitch:b"]);
    apply(s, { type: "snapshot" }); // no avatars key: none
    expect(s.avatars.size).toBe(0);
  });

  it("ignores commands for avatars it doesn't have", () => {
    const s = newScene();
    for (const cmd of [
      { type: "despawn", id: "x" },
      { type: "move", id: "x", state: "walk", x: 5, speed: 5 },
      { type: "say", id: "x", parts: [] },
    ] as Command[]) {
      apply(s, cmd);
    }
    expect(s.avatars.size).toBe(0);
  });

  it("walks to the target at the given speed and faces the way it goes", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
    apply(s, { type: "move", id: "twitch:a", state: "walk", x: 400, speed: 100 });
    const a = s.avatars.get("twitch:a")!;
    expect(a.facing).toBe(-1);
    run(s, 500);
    expect(a.x).toBeCloseTo(450, 0);
    run(s, 1000);
    expect(a.x).toBe(400); // arrives and stays, no overshoot
    apply(s, { type: "move", id: "twitch:a", state: "idle", x: 400 });
    expect(a.speed).toBe(0);
  });

  it("an idle move snaps to the server's position", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
    apply(s, { type: "move", id: "twitch:a", state: "idle", x: 510 });
    expect(s.avatars.get("twitch:a")!.x).toBe(510);
  });

  it("dancing, sitting and hugging stop a walk where the server says", () => {
    for (const state of ["dance", "sit", "hug"] as const) {
      const s = newScene();
      apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
      apply(s, { type: "move", id: "twitch:a", state: "walk", x: 900, speed: 100 });
      run(s, 500);
      apply(s, { type: "move", id: "twitch:a", state, x: 552 });
      run(s, 500);
      const a = s.avatars.get("twitch:a")!;
      expect([a.state, a.x]).toEqual([state, 552]);
    }
  });

  it("a snapshot mid-dance or mid-sit picks the state up", () => {
    const s = newScene();
    apply(s, { type: "snapshot", avatars: [{ ...slime("twitch:a", 100), state: "dance" }, { ...slime("twitch:b", 200), state: "sit" }] });
    expect([...s.avatars.values()].map((a) => a.state)).toEqual(["dance", "sit"]);
  });

  it("bubbles expire, and unsay only removes the named message", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
    apply(s, { type: "say", id: "twitch:a", message_id: "m1", parts: [{ type: "text", text: "hi" }], ttl_ms: 1000 });
    const a = s.avatars.get("twitch:a")!;
    apply(s, { type: "unsay", id: "twitch:a", message_id: "other" });
    expect(a.bubble?.messageId).toBe("m1");
    run(s, 1100);
    expect(a.bubble).toBeNull();

    apply(s, { type: "say", id: "twitch:a", message_id: "m2", parts: [], ttl_ms: 5000 });
    apply(s, { type: "unsay", id: "twitch:a", message_id: "m2" });
    expect(a.bubble).toBeNull();
  });

  it("despawn fades out, then the avatar is gone", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
    apply(s, { type: "say", id: "twitch:a", parts: [{ type: "text", text: "bye" }] });
    apply(s, { type: "despawn", id: "twitch:a" });
    const a = s.avatars.get("twitch:a")!;
    expect(a.bubble).toBeNull();
    run(s, FADE_MS / 2);
    expect(opacity(a, s.time)).toBeGreaterThan(0.3);
    expect(opacity(a, s.time)).toBeLessThan(0.7);
    run(s, FADE_MS);
    expect(s.avatars.has("twitch:a")).toBe(false);
  });

  it("an action plays over the state, then stops", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
    apply(s, { type: "act", id: "twitch:a", name: "attack" });
    expect(s.avatars.get("twitch:a")!.action).toBe("attack");
    run(s, ACTION_MS + STEP_MS);
    expect(s.avatars.get("twitch:a")!.action).toBeNull();
  });
});

describe("tagText", () => {
  it("shows a hero's level when it's sent, and drops it when it isn't", () => {
    const s = newScene();
    const a: Avatar = { id: "x", name: "Bob", color: "#fff", pack: "questwright", sprite: "bard", x: 0, facing: 1, state: "idle" };
    apply(s, { type: "spawn", avatar: { ...a, level: 12 } });
    expect(tagText(s.avatars.get("x")!)).toBe("Bob · Lv 12");
    apply(s, { type: "update", id: "x", avatar: a });
    expect(tagText(s.avatars.get("x")!)).toBe("Bob");
  });
});

describe("update", () => {
  it("changes the look and keeps position and state", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 500) });
    apply(s, { type: "move", id: "twitch:a", state: "walk", x: 700, speed: 60 });
    run(s, 1000);
    apply(s, { type: "update", id: "twitch:a", avatar: { ...slime("twitch:a", 0), sprite: "bot", color: "#ff8800" } });
    const a = s.avatars.get("twitch:a")!;
    expect([a.sprite, a.color, a.state, a.targetX]).toEqual(["bot", "#ff8800", "walk", 700]);
    expect(a.x).toBeGreaterThan(555); // about a second of walking at 60/s from 500
    expect(a.x).toBeLessThan(565);
  });
});

describe("a scripted scene", () => {
  it("matches its snapshot", () => {
    const s = newScene();
    const script: [number, Command][] = [
      [0, { type: "snapshot", avatars: [slime("twitch:a", 300)] }],
      [100, { type: "spawn", avatar: { ...slime("youtube:b", 1500), color: "#66b8ff", facing: -1 } }],
      [200, { type: "say", id: "youtube:b", message_id: "y1", parts: [{ type: "text", text: "is that the 2019 board?" }], ttl_ms: 3000 }],
      [300, { type: "move", id: "twitch:a", state: "walk", x: 600, speed: 60 }],
      [1000, { type: "move", id: "youtube:b", state: "jump" }],
      [1500, { type: "move", id: "youtube:b", state: "fall" }],
      [1900, { type: "move", id: "youtube:b", state: "idle", x: 1500 }],
      [2500, { type: "act", id: "twitch:a", name: "attack" }],
      [4000, { type: "despawn", id: "youtube:b" }],
    ];
    const frames: unknown[] = [];
    let i = 0;
    for (let t = 0; t <= 6000; t += 500) {
      while (i < script.length && script[i]![0] <= t) apply(s, script[i++]![1]);
      frames.push({
        t,
        avatars: [...s.avatars.values()].map((a) => ({
          id: a.id,
          x: Math.round(a.x),
          facing: a.facing,
          state: a.state,
          action: a.action,
          bubble: a.bubble?.parts.map((p) => p.text).join("") ?? null,
          opacity: Math.round(opacity(a, s.time) * 100) / 100,
        })),
      });
      run(s, 500);
    }
    expect(frames).toMatchSnapshot();
  });
});

describe("FixedStep", () => {
  it("steps at a fixed rate whatever the frame time", () => {
    let steps = 0;
    const fs = new FixedStep(() => steps++, 10);
    expect(fs.advance(25)).toBe(2);
    expect(fs.alpha).toBeCloseTo(0.5);
    expect(fs.advance(5)).toBe(1);
    expect(steps).toBe(3);
  });

  it("doesn't fast-forward after a stall", () => {
    let steps = 0;
    const fs = new FixedStep(() => steps++, 10, 5);
    fs.advance(10_000);
    expect(steps).toBe(5);
  });
});

describe("resolveAnimation", () => {
  const only = (...names: string[]) => (n: string) => names.includes(n);
  it("falls back the way the pack docs say", () => {
    expect(resolveAnimation("fall", only("idle", "walk", "jump"))).toBe("jump");
    expect(resolveAnimation("fall", only("idle", "walk"))).toBe("idle");
    expect(resolveAnimation("attack", only("idle", "walk"))).toBe("idle");
    expect(resolveAnimation("walk", only("idle", "walk"))).toBe("walk");
    expect(resolveAnimation("dance", only("idle"))).toBe("idle");
    // Dancing, sitting and hugging use the pack's own art, or what every pack has.
    expect(resolveAnimation("dance", only("idle", "walk"))).toBe("walk");
    for (const own of ["dance", "sit", "hug"]) expect(resolveAnimation(own, only("idle", "walk", own))).toBe(own);
    expect(resolveAnimation("sit", only("idle", "walk"))).toBe("idle");
    expect(resolveAnimation("hug", only("idle", "walk"))).toBe("idle");
  });
});

describe("animationFor", () => {
  const scene = () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: { ...slime("twitch:a", 100), state: "sit" } });
    return { s, a: s.avatars.get("twitch:a")!, move: (state: "idle" | "walk") => apply(s, { type: "move", id: "twitch:a", state, x: 100 }) };
  };

  it("gets up from a sit, once, for as long as the pack's stand takes", () => {
    const { s, a, move } = scene();
    expect(animationFor(a, s.time, 500)).toBe("sit");
    move("idle");
    expect(animationFor(a, s.time, 500)).toBe("stand");
    expect(animationFor(a, s.time + 499, 500)).toBe("stand");
    expect(animationFor(a, s.time + 500, 500)).toBe("idle");
    expect(animationFor(a, s.time, 0)).toBe("idle"); // no stand in the pack
    move("idle"); // idle to idle isn't getting up
    expect(animationFor(a, s.time, 500)).toBe("idle");
  });

  it("doesn't get up while walking off or attacking", () => {
    const { s, a, move } = scene();
    move("walk");
    expect(animationFor(a, s.time, 500)).toBe("walk");
    apply(s, { type: "move", id: "twitch:a", state: "sit", x: 100 });
    move("idle");
    apply(s, { type: "act", id: "twitch:a", name: "attack" });
    expect(animationFor(a, s.time, 500)).toBe("attack");
    run(s, ACTION_MS + STEP_MS);
    expect(animationFor(a, s.time, 5000)).toBe("idle");
  });
});

describe("motion", () => {
  const still = { lift: 0, flip: 1, lean: 0, wide: 1, tall: 1 };
  it("leaves the other states alone", () => {
    for (const s of ["idle", "walk"] as const) expect(motion(s, 1234)).toEqual(still);
  });
  it("a jump goes up, meets the fall at the top and lands", () => {
    const up = [0, 100, 250, 400, 500].map((ms) => motion("jump", 7000 + ms, false, 7000).lift);
    const down = [0, 100, 200, 300, 400].map((ms) => motion("fall", 7500 + ms, false, 7500).lift);
    expect(up[0]).toBe(0);
    expect(up).toEqual([...up].sort((a, b) => a - b));
    expect(up[4]).toBeGreaterThan(motion("dance", 200).lift); // more than a dance step
    expect(down[0]).toBe(up[4]);
    expect(down).toEqual([...down].sort((a, b) => b - a));
    expect(down[4]).toBe(0);
    // The server's next move can be late: hang at the top, stay on the ground.
    expect(motion("jump", 9000, false, 7000).lift).toBe(up[4]);
    expect(motion("fall", 9000, false, 7500).lift).toBe(0);
    for (const s of ["jump", "fall"] as const) expect(motion(s, 7200, true, 7000)).toEqual(still);
  });
  it("a jump is timed from when its move came", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 100) });
    run(s, 1000);
    apply(s, { type: "move", id: "twitch:a", state: "jump", x: 100 });
    const a = s.avatars.get("twitch:a")!;
    expect(a.since).toBe(s.time);
    expect(motion(a.state, s.time, false, a.since).lift).toBe(0);
    run(s, 250);
    expect(motion(a.state, s.time, false, a.since).lift).toBeGreaterThan(5);
  });
  it("a dance hops, lands on the beat and turns around", () => {
    expect(motion("dance", 0).lift).toBe(0);
    expect(motion("dance", 200).lift).toBeCloseTo(4);
    expect(motion("dance", 400).lift).toBeCloseTo(0);
    expect([200, 600, 1000, 1400, 1800].map((t) => motion("dance", t).flip)).toEqual([1, 1, -1, -1, 1]);
    expect(motion("dance", 200).lean).toBeCloseTo(-motion("dance", 600).lean);
  });
  it("a sitter is low and doesn't move; a hugger leans in", () => {
    expect(motion("sit", 0).tall).toBeLessThan(1);
    // A pack's own art isn't squashed or leaned on top.
    for (const s of ["dance", "sit", "hug"] as const) expect(motion(s, 200, true)).toEqual(motion("idle", 0));
    expect(motion("sit", 0)).toEqual(motion("sit", 777));
    for (const t of [0, 200, 399]) expect(motion("hug", t).lean).toBeGreaterThan(0);
  });
});

describe("toScreen", () => {
  it("scales stage units to the canvas", () => {
    expect(toScreen(960, 1920)).toBe(960);
    expect(toScreen(960, 1280)).toBe(640);
    expect(toScreen(1920, 800)).toBe(800);
  });
});

describe("effects", () => {
  const spec = { particles: 10, colors: ["#ff0000"], shape: "square" as const, size: 3, speed: 100, gravity: 200, life_ms: 500 };

  it("burst above the avatar, fall under gravity, and expire", () => {
    let seed = 1;
    const s = newScene(() => ((seed = (seed * 16807) % 2147483647) / 2147483647));
    apply(s, { type: "spawn", avatar: slime("twitch:a", 800) });
    apply(s, { type: "effect", id: "twitch:a", name: "confetti", effect_spec: spec });
    expect(s.particles).toHaveLength(10);
    for (const p of s.particles) {
      expect(p.stageX).toBe(800);
      expect(p.avatar).toBe("twitch:a");
      expect(p.vy).toBeLessThan(0); // all start going up
    }
    const vy0 = s.particles[0]!.vy;
    run(s, 100);
    expect(s.particles[0]!.vy).toBeGreaterThan(vy0); // gravity pulls down
    run(s, 450);
    expect(s.particles).toHaveLength(0);
  });

  it("ignores effects without a spec, and caps the total", () => {
    const s = newScene();
    apply(s, { type: "spawn", avatar: slime("twitch:a", 800) });
    apply(s, { type: "effect", id: "twitch:a", name: "mystery" });
    expect(s.particles).toHaveLength(0);
    for (let i = 0; i < 200; i++) apply(s, { type: "effect", id: "twitch:a", name: "x", effect_spec: { ...spec, particles: 50 } });
    expect(s.particles.length).toBe(1500);
  });
});
