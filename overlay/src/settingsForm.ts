// The pure parts of the settings page: turning form values into settings
// and back. Kept apart from the DOM so they're tested in Node.

/** lines splits a textarea into trimmed, non-empty lines, deduplicated case-insensitively. */
export function lines(text: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of text.split(/[\n,]/)) {
    const l = raw.trim();
    if (l && !seen.has(l.toLowerCase())) {
      seen.add(l.toLowerCase());
      out.push(l);
    }
  }
  return out;
}

/** pairs turns rows of [title, action] into a map, skipping blank titles. */
export function pairs(rows: [string, string][]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of rows) {
    const key = k.trim();
    if (key) out[key] = v;
  }
  return out;
}

/** int reads a whole number from a field, or fallback when it isn't one. */
export function int(value: string, fallback: number): number {
  const n = Number(value);
  return Number.isFinite(n) && value.trim() !== "" ? Math.round(n) : fallback;
}

/** A pack's checkbox. */
export interface PackRow {
  id: string;
  label: string;
  on: boolean;
}

/**
 * packRows is a checkbox per loaded pack, then one per pack that's on but isn't
 * loaded: saving the page keeps those, so a folder that comes back is still on.
 */
export function packRows(loaded: { id: string; name: string }[], on: string[]): PackRow[] {
  const known = new Set(loaded.map((p) => p.id));
  return [
    ...loaded.map((p) => ({ id: p.id, label: `${p.name} (${p.id})`, on: on.includes(p.id) })),
    ...[...new Set(on)].filter((id) => !known.has(id)).map((id) => ({ id, label: `${id} — not loaded`, on: true })),
  ];
}
