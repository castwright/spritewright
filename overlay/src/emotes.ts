// The /emotes page: emote effects over the whole canvas. Its own page and
// socket, so a stream that doesn't want them never loads any of it.

import { Application } from "pixi.js";
import { emoteMotions } from "./emoteAnimate";
import { EmoteView } from "./emoteView";
import { readEmoteOptions } from "./options";
import { connect, socketURL } from "./socket";
import { stageOptions } from "./stage";

const app = new Application();
// Emotes are pictures, not pixel art: let them move between pixels.
await app.init({ ...stageOptions(window), roundPixels: false });
document.body.appendChild(app.canvas);

const { scale, animate } = readEmoteOptions(location.search);
const view = new EmoteView(app, animate ? emoteMotions() : null);
app.ticker.add(() => view.sync());

connect({
  url: socketURL(location, "/ws/emotes"),
  onCommand: (cmd) => {
    if (cmd.type === "emotes") void view.play({ ...cmd.burst, size: cmd.burst.size * scale });
    if (cmd.type === "emotes_drop") view.drop(cmd.urls);
  },
});

// For checking an effect by hand: window.spritewright.
Object.assign(window, { spritewright: { view, app } });
