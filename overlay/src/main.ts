import { Application } from "pixi.js";
import { FixedStep, apply, newScene, step } from "./model";
import { readOptions } from "./options";
import { Packs, packsURL } from "./packs";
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

app.ticker.add((t) => {
  stats?.frame();
  loop.advance(t.deltaMS);
  view.sync(scene);
});

connect({ url: socketURL(location), onCommand: (cmd) => apply(scene, cmd) });

// For CI, the bench and checking a scene by hand: window.spritewright.
// view.count is how many avatars are drawn; stats is null without ?stats=1.
Object.assign(window, { spritewright: { scene, view, app, stats } });
