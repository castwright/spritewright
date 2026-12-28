import { Application } from "pixi.js";
import { FixedStep, apply, newScene, step } from "./model";
import { readOptions } from "./options";
import { Packs, packsURL } from "./packs";
import { Pace, Redraw } from "./redraw";
import { connect, socketURL } from "./socket";
import { stageOptions } from "./stage";
import { statsBox } from "./statsBox";
import { View } from "./view";

const app = new Application();
await app.init(stageOptions(window));
document.body.appendChild(app.canvas);

const opts = readOptions(location.search);
const scene = newScene();
const view = new View(app, new Packs(packsURL(location.href)), opts);
const loop = new FixedStep((dt) => step(scene, dt));

const stats = opts.stats ? statsBox("avatars", () => view.count) : null;

const redraw = new Redraw();
const pace = new Pace(opts.fps);
let waited = 0; // ms since the last frame used

app.ticker.remove(app.render, app); // it draws every frame, changed or not
app.ticker.add((t) => {
  waited += t.deltaMS;
  if (!pace.due(performance.now())) return;
  stats?.frame();
  loop.advance(waited);
  waited = 0;
  if (redraw.due(view.sync(scene), view.count > 0, performance.now())) app.render();
});

connect({ url: socketURL(location), onCommand: (cmd) => apply(scene, cmd) });

// For CI, the bench and checking a scene by hand: window.spritewright.
// view.count is how many avatars are drawn; stats is null without ?stats=1.
Object.assign(window, { spritewright: { scene, view, app, stats } });
