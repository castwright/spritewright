// The /emotes page: emote effects over the whole canvas. Its own page and
// socket, so a stream that doesn't want them never loads any of it.

import { Application } from "pixi.js";
import { emoteMotions } from "./emoteAnimate";
import { EmoteView } from "./emoteView";
import { readEmoteOptions } from "./options";
import { Pace, Redraw } from "./redraw";
import { connect, socketURL } from "./socket";
import { stageOptions } from "./stage";
import { statsBox } from "./statsBox";

const app = new Application();
// Emotes are pictures, not pixel art: let them move between pixels.
await app.init({ ...stageOptions(window), roundPixels: false });
document.body.appendChild(app.canvas);

const opts = readEmoteOptions(location.search);
const view = new EmoteView(app, opts.animate ? emoteMotions() : null);
const stats = opts.stats ? statsBox("emotes", () => view.drawn) : null;
const redraw = new Redraw();
const pace = new Pace(opts.fps);

app.ticker.remove(app.render, app); // it draws every frame, changed or not
app.ticker.add(() => {
  if (!pace.due(performance.now())) return;
  stats?.frame();
  view.sync();
  const showing = view.drawn > 0;
  if (redraw.due(showing, showing, performance.now())) app.render();
  // Most of a stream has nothing in the air. The next command starts it again.
  if (!view.busy && !stats) app.ticker.stop();
});

connect({
  url: socketURL(location, "/ws/emotes"),
  onCommand: (cmd) => {
    if (cmd.type === "emotes") void view.play({ ...cmd.burst, size: cmd.burst.size * opts.scale });
    if (cmd.type === "emotes_drop") view.drop(cmd.urls);
    app.ticker.start();
  },
});

// For CI and checking an effect by hand: window.spritewright. view.drawn is
// how many emotes are on screen; stats is null without ?stats=1.
Object.assign(window, { spritewright: { view, app, stats } });
