// Turns an emote's file into frames. The browser's parts come in as
// arguments, so the limits and the clean-up are testable without one.

import type { MotionLoader } from "./emoteMotion";

export interface DecodeLimits {
  fileBytes: number;
  frames: number;
  pixels: number; // all of one emote's frames together
}

/** The parts of a VideoFrame that are used here. */
export type DecodedFrame = Pick<VideoFrame, "displayWidth" | "displayHeight" | "duration" | "close">;

/** The parts of an ImageDecoder that are used here. */
export interface FrameDecoder<F extends DecodedFrame> {
  readonly tracks: { readonly ready: Promise<unknown>; readonly selectedTrack: { readonly frameCount: number } | null };
  readonly completed: Promise<unknown>;
  decode(options: { frameIndex: number }): Promise<{ image: F }>;
  close(): void;
}

export interface Tools<F extends DecodedFrame, T> {
  fetch(url: string, init: RequestInit): Promise<Response>;
  /** open starts a decoder, or is null for a type the browser can't decode. */
  open(data: Uint8Array<ArrayBuffer>, type: string): Promise<FrameDecoder<F> | null>;
  convert(frame: F): Promise<T>;
}

/** Decoded frames are kept twice: by the page, and by the GPU once drawn. */
const BYTES_PER_PIXEL = 8;

/** frameTime is how long a frame shows, in ms. Browsers play 0 and 10 ms ones at 100, and emotes are made to look right there. */
export function frameTime(microseconds: number | null): number {
  const ms = (microseconds ?? 0) / 1000;
  return ms > 10 ? ms : 100;
}

/** animatedType tells from a file's first bytes which animated format it could be. Emote URLs don't say, and not every CDN's Content-Type does. */
export function animatedType(b: Uint8Array): string | null {
  const text = (from: number, to: number) => String.fromCharCode(...b.subarray(from, to));
  if (text(0, 4) === "GIF8") return "image/gif";
  if (text(0, 4) === "RIFF" && text(8, 12) === "WEBP") return "image/webp";
  if (text(4, 8) === "ftyp" && /avi[fs]/.test(text(8, 40))) return "image/avif";
  return null;
}

/** readUpTo reads a body, or gives up and is null once it's over max bytes. */
export async function readUpTo(res: Response, max: number): Promise<Uint8Array<ArrayBuffer> | null> {
  if (!res.body) return null;
  if (Number(res.headers.get("content-length")) > max) {
    await res.body.cancel();
    return null;
  }
  const reader = res.body.getReader();
  const chunks: Uint8Array[] = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    size += value.length;
    if (size > max) {
      await reader.cancel();
      return null;
    }
    chunks.push(value);
  }
  const all = new Uint8Array(size);
  let at = 0;
  for (const c of chunks) {
    all.set(c, at);
    at += c.length;
  }
  return all;
}

/** motionLoader loads emotes with tools, within limits. */
export function motionLoader<F extends DecodedFrame, T>(tools: Tools<F, T>, limits: DecodeLimits): MotionLoader<T> {
  return async (url, { width, height }, { signal, reserve, keep }) => {
    const pixels = width * height;
    if (pixels * 2 > limits.pixels) return false; // two frames are already too many

    const res = await tools.fetch(url, { mode: "cors", credentials: "omit", signal });
    if (!res.ok) {
      await res.body?.cancel();
      throw new Error(`HTTP ${res.status}`);
    }
    const data = await readUpTo(res, limits.fileBytes);
    const type = data && animatedType(data);
    if (!type) return false;

    let decoder: FrameDecoder<F> | null = null;
    // Closing it is what stops a decode that's under way.
    const close = () => decoder?.close();
    let full = false;
    try {
      decoder = await tools.open(data, type);
      if (!decoder) return false;
      signal.addEventListener("abort", close);
      await decoder.tracks.ready;
      await decoder.completed; // or frameCount may be short
      const count = decoder.tracks.selectedTrack?.frameCount ?? 0;
      if (count < 2 || count > limits.frames || count * pixels > limits.pixels) return false;
      if (!reserve(count * pixels * BYTES_PER_PIXEL)) {
        full = true;
        throw new Error("no room");
      }
      for (let i = 0; i < count; i++) {
        signal.throwIfAborted();
        const { image } = await decoder.decode({ frameIndex: i });
        try {
          // Room was made for this size and no other.
          if (image.displayWidth !== width || image.displayHeight !== height) return false;
          keep(await tools.convert(image), frameTime(image.duration));
        } finally {
          image.close();
        }
      }
      return true;
    } catch (err) {
      // A file that doesn't decode won't next time either.
      if (signal.aborted || full) throw err;
      return false;
    } finally {
      signal.removeEventListener("abort", close);
      close();
    }
  };
}
