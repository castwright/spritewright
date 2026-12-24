import { ImageSource, Texture } from "pixi.js";
import { motionLoader } from "./emoteDecode";
import { EmoteMotions } from "./emoteMotion";

const MB = 1024 * 1024;

/** emoteMotions plays emotes as textures, or is null in a browser that can't decode them frame by frame. */
export function emoteMotions(): EmoteMotions<Texture> | null {
  if (typeof ImageDecoder === "undefined" || typeof createImageBitmap === "undefined") return null;
  const load = motionLoader<VideoFrame, Texture>(
    {
      fetch: (url, init) => fetch(url, init),
      open: async (data, type) =>
        (await ImageDecoder.isTypeSupported(type)) ? new ImageDecoder({ data, type, preferAnimation: true }) : null,
      convert: async (frame) => new Texture({ source: new ImageSource({ resource: await createImageBitmap(frame) }) }),
    },
    // Room for a 384x128 7TV emote with 120 frames.
    { fileBytes: 8 * MB, frames: 256, pixels: 6_000_000 },
  );
  return new EmoteMotions(load, destroy, { kept: 200, bytes: 256 * MB, loads: 2, loadTime: 20_000 });
}

function destroy(t: Texture): void {
  const bitmap = t.source.resource as ImageBitmap;
  t.destroy(true);
  bitmap.close(); // Pixi only lets go of it
}
