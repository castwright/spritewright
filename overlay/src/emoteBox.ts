// The part of an emote that's drawn on. Plenty have wide see-through margins,
// and in a spelled word that leaves some letters small and full of gaps.

/** A part of an image, in shares of its width and height. */
export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export const WHOLE: Box = { left: 0, top: 0, right: 1, bottom: 1 };

const FAINT = 32; // of 255: a shadow or a glow this thin doesn't count
const MAX_ZOOM = 3; // or a speck fills its cell with blur

/** drawnBox finds the box around what's drawn in RGBA pixels, or null when nothing is. */
export function drawnBox(rgba: ArrayLike<number>, width: number, height: number): Box | null {
  let [left, top, right, bottom] = [width, height, 0, 0];
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      if (rgba[(y * width + x) * 4 + 3]! < FAINT) continue;
      left = Math.min(left, x);
      right = Math.max(right, x + 1);
      top = Math.min(top, y);
      bottom = Math.max(bottom, y + 1);
    }
  }
  if (right === 0) return null;
  return { left: left / width, top: top / height, right: right / width, bottom: bottom / height };
}

/** around is the box that holds every one of boxes; the whole image when there are none. */
export function around(boxes: readonly (Box | null)[]): Box {
  const found = boxes.filter((b) => b !== null);
  if (found.length === 0) return WHOLE;
  return {
    left: Math.min(...found.map((b) => b.left)),
    top: Math.min(...found.map((b) => b.top)),
    right: Math.max(...found.map((b) => b.right)),
    bottom: Math.max(...found.map((b) => b.bottom)),
  };
}

/** fit is how to draw a width x height image so box fills a square this size: its scale, and the point of it, in shares, to put at the middle. */
export function fit(box: Box, width: number, height: number, size: number): { scale: number; x: number; y: number } {
  const whole = size / Math.max(width, height, 1);
  const drawn = size / Math.max((box.right - box.left) * width, (box.bottom - box.top) * height, 1);
  return { scale: Math.min(drawn, whole * MAX_ZOOM), x: (box.left + box.right) / 2, y: (box.top + box.bottom) / 2 };
}
