import { describe, expect, it } from "vitest";
import { backoff, connect, socketURL } from "./socket";
import { parseCommand, type Command } from "./wire";

// FakeSocket records every socket connect() opens.
class FakeSocket {
  static all: FakeSocket[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((ev: { data: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  closed = false;
  constructor(public url: string) {
    FakeSocket.all.push(this);
  }
  close() {
    this.closed = true;
    this.onclose?.();
  }
  // helpers
  open() {
    this.onopen?.();
  }
  send(data: unknown) {
    this.onmessage?.({ data });
  }
  drop() {
    this.onclose?.();
  }
}

function setup() {
  FakeSocket.all = [];
  const timers: { fn: () => void; ms: number }[] = [];
  const got: Command[] = [];
  let stale = 0;
  const conn = connect({
    url: "ws://127.0.0.1:3232/ws",
    onCommand: (c) => got.push(c),
    onStale: () => stale++,
    WebSocket: FakeSocket as unknown as new (url: string) => WebSocket,
    setTimeout: (fn, ms) => timers.push({ fn, ms }),
  });
  return { conn, timers, got, stale: () => stale, last: () => FakeSocket.all[FakeSocket.all.length - 1]! };
}

describe("socketURL", () => {
  it("uses ws for http and wss for https, same host", () => {
    expect(socketURL({ protocol: "http:", host: "127.0.0.1:3232" })).toBe("ws://127.0.0.1:3232/ws");
    expect(socketURL({ protocol: "https:", host: "example.test" })).toBe("wss://example.test/ws");
    expect(socketURL({ protocol: "http:", host: "127.0.0.1:3232" }, "/ws/emotes")).toBe("ws://127.0.0.1:3232/ws/emotes");
  });
});

describe("backoff", () => {
  it("doubles from 1 s and stops at 10 s", () => {
    expect([0, 1, 2, 3, 4, 5].map(backoff)).toEqual([1000, 2000, 4000, 8000, 10000, 10000]);
  });
});

describe("parseCommand", () => {
  it("reads commands and ignores anything else", () => {
    expect(parseCommand('{"type":"despawn","id":"twitch:a"}')).toEqual({ type: "despawn", id: "twitch:a" });
    expect(parseCommand("not json")).toBeNull();
    expect(parseCommand('{"id":"no type"}')).toBeNull();
    expect(parseCommand("42")).toBeNull();
    expect(parseCommand(new ArrayBuffer(2))).toBeNull();
  });
});

describe("connect", () => {
  it("delivers commands from the socket", () => {
    const { got, last } = setup();
    last().open();
    last().send('{"type":"snapshot"}');
    last().send("junk");
    last().send('{"type":"act","id":"twitch:a","name":"jump"}');
    expect(got.map((c) => c.type)).toEqual(["snapshot", "act"]);
  });

  it("reconnects with backoff, and resets it once a connection opens", () => {
    const { timers, last } = setup();
    last().drop(); // never opened
    expect(timers.map((t) => t.ms)).toEqual([1000]);
    timers[0]!.fn();
    expect(FakeSocket.all).toHaveLength(2);
    last().drop();
    expect(timers.map((t) => t.ms)).toEqual([1000, 2000]);
    timers[1]!.fn();
    last().open(); // it worked: back to 1 s next time
    last().drop();
    expect(timers.map((t) => t.ms)).toEqual([1000, 2000, 1000]);
  });

  it("says when the server has something newer than the page loaded", () => {
    const { timers, last, stale } = setup();
    const back = (snapshot: string) => {
      last().drop();
      timers[timers.length - 1]!.fn();
      last().open();
      last().send(snapshot);
    };
    last().open();
    last().send('{"type":"snapshot","build":"a"}');
    back('{"type":"snapshot","build":"a"}'); // a plain restart
    back('{"type":"snapshot"}'); // an older spritewright, from before it said
    expect(stale()).toBe(0);
    back('{"type":"snapshot","build":"b"}');
    expect(stale()).toBe(1);
  });

  it("stops for good on close", () => {
    const { conn, timers, last } = setup();
    last().open();
    conn.close();
    expect(last().closed).toBe(true);
    expect(timers).toHaveLength(0);
  });
});
