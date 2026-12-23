import { Texture } from "pixi.js";

// Emote textures by URL. Emote URLs have no file extension (Twitch's end in
// /1.0), so they're loaded as plain images rather than through Assets,
// which picks a loader by extension.
const emotes = new Map<string, Promise<Texture | null>>();

/** emoteTexture loads an emote once; null when it can't be loaded, and then the next ask tries again. */
export function emoteTexture(url: string): Promise<Texture | null> {
  let p = emotes.get(url);
  if (!p) {
    p = new Promise((resolve) => {
      const img = new Image();
      img.crossOrigin = "anonymous";
      img.onload = () => resolve(Texture.from(img));
      img.onerror = () => {
        emotes.delete(url);
        resolve(null);
      };
      img.src = url;
    });
    emotes.set(url, p);
  }
  return p;
}
