import { Application } from "pixi.js";
import { connect, socketURL } from "./socket";
import { stageOptions } from "./stage";

const app = new Application();
await app.init(stageOptions(window));
document.body.appendChild(app.canvas);

// The renderer (#4) draws these; until then they're only logged.
connect({ url: socketURL(location), onCommand: (cmd) => console.debug("spritewright", cmd) });
