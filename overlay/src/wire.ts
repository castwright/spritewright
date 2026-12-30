// What the server sends over /ws. Mirrors internal/wire/wire.go; change
// both together.

export type AvatarState = "idle" | "walk" | "jump" | "fall" | "dance" | "sit" | "hug";

export interface Part {
  type: "text" | "emote";
  text?: string;
  url?: string;
  alt?: string;
}

export interface Avatar {
  id: string;
  name: string;
  color: string;
  pack: string;
  sprite: string;
  x: number;
  facing: 1 | -1;
  state: AvatarState;
  level?: number; // their questwright hero's; absent when it isn't shown
}

/** A particle burst, sent with each effect so effects are data, not code. */
export interface EffectSpec {
  particles: number;
  colors: string[];
  shape: "square" | "circle";
  size: number;
  speed: number; // px/s
  gravity: number; // px/s²
  life_ms: number;
}

/** One emote effect across the canvas. Sizes are for a 1920-wide canvas. */
export interface EmoteBurst {
  preset: "explode" | "fountain" | "rain" | "firework" | "spell";
  urls?: string[]; // absent: throw the page's own shapes
  count?: number;
  size: number;
  spread_ms: number; // how long they keep coming; for spell, how long the word stays
  shells?: number; // firework
  text?: string; // spell
  land?: boolean; // land on the bottom edge and pile up, instead of falling off it
}

export type Command =
  | { type: "snapshot"; avatars?: Avatar[]; build?: string } // avatars: absent when there are none
  | { type: "spawn"; avatar: Avatar }
  | { type: "despawn"; id: string }
  | { type: "move"; id: string; state: AvatarState; x?: number; speed?: number }
  | { type: "say"; id: string; message_id?: string; parts?: Part[]; ttl_ms?: number }
  | { type: "unsay"; id: string; message_id?: string }
  | { type: "act"; id: string; name: string }
  | { type: "effect"; id: string; name: string; effect_spec?: EffectSpec }
  | { type: "emotes"; burst: EmoteBurst } // only sent to /emotes
  | { type: "emotes_drop"; urls?: string[] } // so is this; absent: everything
  | { type: "update"; id: string; avatar: Avatar }; // name, colour or look; keeps position and state

/** parseCommand reads one message, or returns null for anything that isn't a command. */
export function parseCommand(data: unknown): Command | null {
  if (typeof data !== "string") return null;
  try {
    const v: unknown = JSON.parse(data);
    if (v && typeof v === "object" && typeof (v as { type?: unknown }).type === "string") {
      return v as Command;
    }
  } catch {
    // not JSON
  }
  return null;
}
