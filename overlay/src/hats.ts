// An avatar in a hat, as the overlay and the panel page both find its picture.

/**
 * HAT_ROOM is how much taller every frame is on the sheet of an avatar in a
 * hat, all of it at the top. The server draws the hats: hats.Room.
 */
export const HAT_ROOM = 24;

/** wearing splits a sprite like slime+crown into the avatar and its hat, "" for none. */
export function wearing(sprite: string): { id: string; hat: string } {
  const [id = "", hat = ""] = sprite.split("+");
  return { id, hat };
}

/** hatSheet is the sheet with that hat drawn on. */
export const hatSheet = (sheet: string, hat: string): string => (hat ? sheet.replace(/\.[^.]*$/, (ext) => `~~${hat}${ext}`) : sheet);
