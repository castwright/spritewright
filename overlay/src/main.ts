import { Application } from "pixi.js";
import { stageOptions } from "./stage";

const app = new Application();
await app.init(stageOptions(window));
document.body.appendChild(app.canvas);
