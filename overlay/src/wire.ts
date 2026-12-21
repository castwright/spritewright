// What the server sends over /ws. Mirrors internal/wire/wire.go; change
// both together.

export type AvatarState = "idle" | "walk" | "jump" | "fall";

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
}

export type Command =
  | { type: "snapshot"; avatars?: Avatar[] } // absent when there are none
  | { type: "spawn"; avatar: Avatar }
  | { type: "despawn"; id: string }
  | { type: "move"; id: string; state: AvatarState; x?: number; speed?: number }
  | { type: "say"; id: string; message_id?: string; parts?: Part[]; ttl_ms?: number }
  | { type: "unsay"; id: string; message_id?: string }
  | { type: "act"; id: string; name: string }
  | { type: "effect"; id: string; name: string }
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
