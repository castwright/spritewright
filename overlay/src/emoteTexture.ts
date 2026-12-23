import { Texture } from "pixi.js";
import { LRU } from "./lru";

// Emote textures by URL. Emote URLs have no file extension (Twitch's end in
// /1.0), so they're loaded as plain images rather than through Assets,
// which picks a loader by extension.
//
// Only the latest are kept, or a long stream's raids pile up. Forgetting one
// doesn't destroy it: anything still drawing it holds on to it, and the
// browser frees it after that. That needs Pixi's own cache skipped too.
const emotes = new LRU<string, Promise<Texture | null>>(200);

/** emoteTexture loads an emote once; null when it can't be loaded, and then the next ask tries again. */
export function emoteTexture(url: string): Promise<Texture | null> {
  let p = emotes.get(url);
  if (!p) {
    p = new Promise((resolve) => {
      const img = new Image();
      img.crossOrigin = "anonymous";
      img.onload = () => resolve(Texture.from(img, true));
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
