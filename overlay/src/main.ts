import { Application } from "pixi.js";
import { FixedStep, apply, newScene, step } from "./model";
import { readOptions } from "./options";
import { Packs } from "./packs";
import { connect, socketURL } from "./socket";
import { stageOptions } from "./stage";
import { View } from "./view";

const app = new Application();
await app.init(stageOptions(window));
document.body.appendChild(app.canvas);

const opts = readOptions(location.search);
const scene = newScene();
const view = new View(app, new Packs("./packs"), opts);
const loop = new FixedStep((dt) => step(scene, dt));

app.ticker.add((t) => {
  loop.advance(t.deltaMS);
  view.sync(scene);
});

connect({ url: socketURL(location), onCommand: (cmd) => apply(scene, cmd) });

// For the bench and for checking a scene by hand: window.spritewright.
Object.assign(window, { spritewright: { scene, view, app } });
