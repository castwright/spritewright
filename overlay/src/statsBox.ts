import { FrameTimes, statsText, type Stats } from "./stats";

/** How often the numbers change: often enough to follow, slow enough to read. */
const EVERY = 250;

/**
 * statsBox puts a small readout in the top left corner. Call frame() once a
 * frame; latest() is the same numbers for a script to read. It's an element
 * over the canvas, not part of it, so the scene being measured doesn't change.
 */
export function statsBox(noun: string, count: () => number): { frame: () => void; latest: () => Stats } {
  const times = new FrameTimes();
  const box = document.createElement("div");
  box.style.cssText =
    "position:fixed;top:8px;left:8px;padding:4px 8px;border-radius:4px;background:rgba(0,0,0,.7);color:#fff;font:14px ui-monospace,monospace;pointer-events:none";
  document.body.append(box);
  document.addEventListener("visibilitychange", () => times.reset());

  const latest = () => ({ ...times.read(performance.now()), count: count() });
  let shown = -Infinity;
  const frame = () => {
    const now = performance.now();
    times.frame(now);
    if (now - shown < EVERY) return;
    shown = now;
    box.textContent = statsText(latest(), noun);
  };
  return { frame, latest };
}
