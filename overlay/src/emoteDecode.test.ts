import { describe, expect, it } from "vitest";
import { animatedType, frameTime, motionLoader, readUpTo, type DecodeLimits } from "./emoteDecode";

const bytes = (s: string) => Uint8Array.from(s, (c) => c.charCodeAt(0));

it("clamps the frame times browsers clamp", () => {
  expect([0, null, 10_000, 11_000, 20_000, 1_500_000].map(frameTime)).toEqual([100, 100, 100, 11, 20, 1500]);
});

it("knows the animated formats by their first bytes", () => {
  const files = ["GIF89a", "RIFF....WEBPVP8X", "....ftypavis", "....ftypmif1....avismif1", "\x89PNG\r\n", "RIFF....WAVE", "....ftypisom", ""];
  expect(files.map((f) => animatedType(bytes(f)))).toEqual(["image/gif", "image/webp", "image/avif", "image/avif", null, null, null, null]);
});

describe("readUpTo", () => {
  const body = (parts: string[]) => {
    const state = { cancelled: false };
    const stream = new ReadableStream<Uint8Array<ArrayBuffer>>({
      pull(c) {
        const p = parts.shift();
        if (p === undefined) c.close();
        else c.enqueue(bytes(p));
      },
      cancel() {
        state.cancelled = true;
      },
    });
    return { state, stream };
  };
  it("joins the chunks up to the limit", async () => {
    expect(await readUpTo(new Response(body(["ab", "cd"]).stream), 4)).toEqual(bytes("abcd"));
  });
  it("stops at the limit", async () => {
    const b = body(["ab", "cd", "ef", "gh"]);
    expect(await readUpTo(new Response(b.stream), 3)).toBeNull();
    expect(b.state.cancelled).toBe(true);
  });
  it("doesn't start on one that says it's too big", async () => {
    const b = body(["ab"]);
    expect(await readUpTo(new Response(b.stream, { headers: { "content-length": "9" } }), 3)).toBeNull();
    expect(b.state.cancelled).toBe(true);
  });
});

describe("motionLoader", () => {
  /** load runs the loader on a file of 2x2 frames with the given times, in µs. */
  function setup(times: number[], over: { limits?: Partial<DecodeLimits>; file?: string; status?: number; unsupported?: boolean; room?: boolean; size?: number; bad?: number } = {}) {
    const abort = new AbortController();
    const log = { fetched: 0, frames: 0, framesClosed: 0, decoderClosed: 0, reserved: [] as number[], kept: [] as [string, number][] };
    const load = motionLoader(
      {
        fetch: async () => {
          log.fetched++;
          return new Response(over.file ?? "GIF89a", { status: over.status ?? 200 });
        },
        open: async () =>
          over.unsupported
            ? null
            : {
                tracks: { ready: Promise.resolve(), selectedTrack: { frameCount: times.length } },
                completed: Promise.resolve(),
                decode: async ({ frameIndex: i }) => {
                  if (i === over.bad) throw new Error("corrupt");
                  log.frames++;
                  return { image: { i, displayWidth: 2, displayHeight: 2, duration: times[i]!, close: () => void log.framesClosed++ } };
                },
                close: () => void log.decoderClosed++,
              },
        convert: async (f: { i: number; displayWidth: number; displayHeight: number; duration: number | null; close(): void }) => "f" + f.i,
      },
      { fileBytes: 100, frames: 4, pixels: 16, ...over.limits },
    );
    const run = (onKeep?: () => void) =>
      load("u", { width: over.size ?? 2, height: over.size ?? 2 }, {
        signal: abort.signal,
        reserve: (n) => (log.reserved.push(n), over.room ?? true),
        keep: (f, ms) => {
          log.kept.push([f, ms]);
          onKeep?.();
        },
      });
    return { abort, log, run };
  }

  it("decodes every frame with its time, and closes what it opened", async () => {
    const { log, run } = setup([20_000, 0, 50_000]);
    expect(await run()).toBe(true);
    expect(log.kept).toEqual([["f0", 20], ["f1", 100], ["f2", 50]]);
    expect(log.reserved).toEqual([3 * 4 * 8]);
    expect([log.framesClosed, log.decoderClosed]).toEqual([3, 1]);
  });

  it("leaves these on their first frame for good", async () => {
    const t = 20_000;
    const cases = {
      "one frame": setup([t]),
      "too many frames": setup([t, t, t], { limits: { frames: 2 } }),
      "too many pixels": setup([t, t, t], { limits: { pixels: 11 } }),
      "too big a file": setup([t, t], { limits: { fileBytes: 5 } }),
      "not an animated format": setup([t, t], { file: "\x89PNG" }),
      "a type the browser can't decode": setup([t, t], { unsupported: true }),
      "frames that aren't the first one's size": setup([t, t], { size: 1 }),
      "a corrupt frame": setup([t, t], { bad: 1 }),
    };
    for (const [name, { log, run }] of Object.entries(cases)) {
      expect(await run(), name).toBe(false);
      expect(log.framesClosed, name).toBe(log.frames);
    }
    expect(cases["a corrupt frame"].log.decoderClosed).toBe(1);
  });

  it("doesn't fetch one that couldn't fit two frames", async () => {
    const { log, run } = setup([20_000, 20_000], { size: 3 });
    expect(await run()).toBe(false);
    expect(log.fetched).toBe(0);
  });

  it("throws when it's worth another try", async () => {
    await expect(setup([1, 1], { status: 503 }).run()).rejects.toThrow("503");
    const full = setup([1, 1], { room: false });
    await expect(full.run()).rejects.toThrow("no room");
    expect([full.log.frames, full.log.decoderClosed]).toEqual([0, 1]);
  });

  it("stops decoding when it's dropped", async () => {
    const { abort, log, run } = setup([1, 1, 1]);
    await expect(run(() => abort.abort())).rejects.toThrow();
    expect([log.kept.length, log.framesClosed]).toEqual([1, 1]);
    expect(log.decoderClosed).toBeGreaterThan(0);
  });
});
