#!/usr/bin/env node
// Open the overlay in a real browser: node scripts/browser-test.mjs [binary]
// Starts spritewright with a demo crowd, opens its pages in headless Chrome
// over the DevTools protocol, and checks each one draws, is see-through and
// logs no errors. CHROME names the browser when it isn't in a usual place.
// There's no frame-rate check: without a GPU the number means nothing.

import { spawn } from "node:child_process";
import { accessSync, constants, cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { delimiter, extname, join, resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { alphaShares } from "./png-alpha.mjs";

const CROWD = 100;
const DEADLINE = 60_000; // for any one thing to happen; a slow runner is fine, a hang isn't
const VIEWPORT = { width: 1280, height: 720, deviceScaleFactor: 1, mobile: false };

const cleanups = [];
const serverLogs = [];
const chromeLog = [];
const pages = [];

/** waitFor polls check until it returns something truthy; it throws at the deadline. */
async function waitFor(what, check, detail = () => "") {
  const end = Date.now() + DEADLINE;
  for (;;) {
    const got = await check();
    if (got) return got;
    if (Date.now() > end) throw new Error(`gave up waiting for ${what}${detail()}`);
    await sleep(100);
  }
}

function runnable(path) {
  try {
    accessSync(path, constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

function findChrome() {
  const { CHROME, PATH = "" } = process.env;
  const names = ["google-chrome", "google-chrome-stable", "chrome", "chromium", "chromium-browser"];
  const onPath = (name) => PATH.split(delimiter).map((dir) => join(dir, name));
  if (CHROME) {
    const found = [CHROME, ...onPath(CHROME)].find(runnable);
    if (!found) throw new Error(`CHROME is ${CHROME}, and that isn't a program`);
    return found;
  }
  const apps = ["Google Chrome", "Chromium"].map((name) => `/Applications/${name}.app/Contents/MacOS/${name}`);
  const found = [...names.flatMap(onPath), ...apps].find(runnable);
  if (!found) throw new Error(`no Chrome here: looked for ${names.join(", ")} on PATH. Install it, or set CHROME to its path`);
  return found;
}

/** start runs a program that's stopped, children and all, at the end. */
function start(program, args, log, options) {
  const child = spawn(program, args, { detached: true, ...options }); // its own process group, to kill whole
  const gone = new Promise((done) => {
    child.once("exit", (code, signal) => done(`exited (${signal ?? code})`));
    child.once("error", (err) => done(`didn't start: ${err.message}`));
  });
  child.state = null;
  void gone.then((why) => (child.state = why));
  for (const out of [child.stdout, child.stderr]) out.setEncoding("utf8").on("data", (text) => log.push(text));
  cleanups.push(async () => {
    try {
      process.kill(-child.pid, "SIGKILL");
    } catch {
      // already gone
    }
    await gone;
  });
  return child;
}

async function startServer(binary, dir, addr = "127.0.0.1:0") { // 0: any free port
  const packs = join(dir, "packs");
  mkdirSync(packs, { recursive: true });
  const env = { ...process.env };
  delete env.CASTWRIGHT_API; // -demo won't run as a plugin
  delete env.CASTWRIGHT_PLUGIN_TOKEN_FILE;
  const args = ["-demo", String(CROWD), "-addr", addr];
  args.push("-config", join(dir, "config.json"), "-db", join(dir, "viewers.db"), "-packs", packs);
  const log = [];
  const server = start(binary, args, log, { env, stdio: ["ignore", "pipe", "pipe"] });
  serverLogs.push(log);
  const base = await waitFor("spritewright to start", () => {
    if (server.state) throw new Error(`spritewright ${server.state}`);
    return /overlay at (http:\S+)\/\n/.exec(log.join(""))?.[1];
  });
  return { server, base };
}

/** Chrome's DevTools protocol, over its pipe: JSON messages with a zero byte after each. */
class Chrome {
  #child;
  #next = 1;
  #waiting = new Map();
  #sessions = new Map(); // session id → what hears its events

  constructor(program, profile) {
    const args = [
      "--headless=new",
      "--remote-debugging-pipe",
      `--user-data-dir=${profile}`,
      "--no-first-run",
      "--no-default-browser-check",
      "--disable-background-networking",
      "--disable-component-update",
      "--disable-extensions",
      "--disable-sync",
      "--use-mock-keychain", // or macOS may ask for a password
      // Runners have no GPU: draw WebGL in software, the same everywhere.
      "--use-angle=swiftshader",
      "--enable-unsafe-swiftshader",
      // Nothing leaves this machine, even if a page tries.
      "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
    ];
    // A runner may not allow Chrome's sandbox, and /dev/shm can be tiny. The
    // only pages opened are ours.
    if (process.env.CI) args.push("--no-sandbox", "--disable-dev-shm-usage");
    this.#child = start(program, args, chromeLog, { stdio: ["ignore", "pipe", "pipe", "pipe", "pipe"] });
    const [, , , commands, messages] = this.#child.stdio;
    commands.on("error", () => {}); // it quit: the wait for an answer says so
    messages.on("error", () => {});
    let rest = "";
    messages.setEncoding("utf8").on("data", (text) => {
      const parts = (rest + text).split("\0");
      rest = parts.pop();
      for (const part of parts) this.#hear(JSON.parse(part));
    });
  }

  #hear(msg) {
    if (msg.id) {
      this.#waiting.get(msg.id)?.(msg);
      this.#waiting.delete(msg.id);
    } else {
      this.#sessions.get(msg.sessionId)?.(msg.method, msg.params);
    }
  }

  listen(sessionId, hear) {
    this.#sessions.set(sessionId, hear);
  }

  async send(method, params = {}, sessionId) {
    const id = this.#next++;
    let answer = null;
    this.#waiting.set(id, (msg) => (answer = msg));
    this.#child.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + "\0");
    const end = Date.now() + DEADLINE;
    while (!answer) {
      if (this.#child.state) throw new Error(`Chrome ${this.#child.state}`);
      if (Date.now() > end) throw new Error(`Chrome didn't answer ${method}`);
      await sleep(5);
    }
    if (answer.error) throw new Error(`${method}: ${answer.error.message}`);
    return answer.result;
  }
}

/** A tab, and everything that went wrong in it. */
class Page {
  problems = [];
  console = [];
  snapshots = 0; // how many times it's connected to spritewright
  #chrome;
  #target;
  #session;
  #base;
  #signIn;
  #urls = new Map(); // request id → its URL, for the ones that fail

  /** open opens base + path. A 401 from under signIn is the page finding out it has to sign in. */
  static async open(chrome, base, path, signIn) {
    const page = new Page();
    page.#signIn = signIn && base + signIn;
    page.path = path;
    pages.push(page);
    page.#chrome = chrome;
    page.#base = base;
    page.#target = (await chrome.send("Target.createTarget", { url: "about:blank" })).targetId;
    page.#session = (await chrome.send("Target.attachToTarget", { targetId: page.#target, flatten: true })).sessionId;
    await page.#watch(page.#session);
    await page.send("Page.enable");
    await page.send("Inspector.enable");
    await page.send("Emulation.setDeviceMetricsOverride", VIEWPORT);
    // Without this a see-through page is photographed on white.
    await page.send("Emulation.setDefaultBackgroundColorOverride", { color: { r: 0, g: 0, b: 0, a: 0 } });
    const { errorText } = await page.send("Page.navigate", { url: base + path });
    if (errorText) throw new Error(`${path} didn't open: ${errorText}`);
    return page;
  }

  /** watch hears a page's or a worker's requests and errors. PixiJS loads images in workers. */
  async #watch(session) {
    this.#chrome.listen(session, (method, params) => this.#hear(method, params));
    for (const domain of ["Runtime", "Log", "Network"]) {
      // A worker has no Log of its own.
      await this.#chrome.send(`${domain}.enable`, {}, session).catch((err) => {
        if (session === this.#session) throw err;
      });
    }
    const auto = { autoAttach: true, waitForDebuggerOnStart: true, flatten: true };
    await this.#chrome.send("Target.setAutoAttach", auto, session);
  }

  #hear(method, p) {
    switch (method) {
      case "Target.attachedToTarget":
        // It's paused until it's being watched. If it's gone by then, that's fine.
        void this.#watch(p.sessionId)
          .then(() => this.#chrome.send("Runtime.runIfWaitingForDebugger", {}, p.sessionId))
          .catch((err) => this.console.push(`[worker] ${err.message}`));
        break;
      case "Runtime.consoleAPICalled": {
        const text = p.args.map((a) => a.value ?? a.description ?? a.type).join(" ");
        this.console.push(`[${p.type}] ${text}`);
        if (p.type === "error" || p.type === "assert") this.problems.push(`console ${p.type}: ${text}`);
        break;
      }
      case "Runtime.exceptionThrown": {
        const e = p.exceptionDetails;
        this.problems.push(`uncaught: ${e.exception?.description ?? e.text}`);
        break;
      }
      case "Log.entryAdded":
        this.console.push(`[${p.entry.source} ${p.entry.level}] ${p.entry.text} ${p.entry.url ?? ""}`);
        if (p.entry.level === "error" && !this.#icon(p.entry.url) && !(/\b401\b/.test(p.entry.text) && this.#turnedAway(p.entry.url))) {
          this.problems.push(`logged: ${p.entry.text} ${p.entry.url ?? ""}`);
        }
        break;
      case "Network.requestWillBeSent":
        this.#urls.set(p.requestId, p.request.url);
        this.#allow(p.request.url);
        break;
      case "Network.webSocketCreated":
        this.#urls.set(p.requestId, p.url);
        this.#allow(p.url);
        break;
      case "Network.responseReceived":
        if (p.response.status >= 400 && !this.#icon(p.response.url) && !(p.response.status === 401 && this.#turnedAway(p.response.url))) {
          this.problems.push(`${p.response.status} for ${p.response.url}`);
        }
        break;
      case "Network.loadingFailed":
        // The page cancels what it no longer needs, like an emote that's over.
        if (!p.canceled) this.problems.push(`request failed: ${p.errorText} ${short(this.#urls.get(p.requestId))}`);
        break;
      case "Network.webSocketFrameReceived":
        if (p.response.payloadData.startsWith('{"type":"snapshot"')) this.snapshots++;
        break;
      case "Network.webSocketFrameError":
        this.problems.push(`socket failed: ${p.errorMessage} ${this.#urls.get(p.requestId)}`);
        break;
      case "Inspector.targetCrashed":
        this.problems.push("the page crashed");
        break;
    }
  }

  /** icon is Chrome asking for a tab icon on its own; the pages have none, and OBS doesn't ask. */
  #icon(url) {
    return url === `${this.#base}/favicon.ico`;
  }

  #turnedAway(url) {
    return !!this.#signIn && !!url?.startsWith(this.#signIn);
  }

  #allow(url) {
    const { protocol, host } = new URL(url);
    if (protocol === "data:" || protocol === "blob:") return; // carried in the page
    if (host !== new URL(this.#base).host) this.problems.push(`request to another host: ${short(url)}`);
  }

  send(method, params) {
    return this.#chrome.send(method, params, this.#session);
  }

  /** ok throws once anything's gone wrong, so a broken page fails now and not at the deadline. */
  ok() {
    if (this.problems.length) throw new Error(`${this.path} had errors`);
  }

  async eval(expression) {
    const { result, exceptionDetails: e } = await this.send("Runtime.evaluate", { expression, returnByValue: true });
    if (e) throw new Error(`${this.path}: ${expression}: ${e.exception?.description ?? e.text}`);
    return result.value;
  }

  /** until waits for expression to pass test, and returns what it was. */
  async until(what, expression, test) {
    let last;
    await waitFor(
      `${what} on ${this.path}`,
      async () => {
        this.ok();
        last = await this.eval(expression);
        return test(last);
      },
      () => ` (last: ${JSON.stringify(last)})`,
    );
    return last;
  }

  async shares() {
    const { data } = await this.send("Page.captureScreenshot", { format: "png" });
    return alphaShares(Buffer.from(data, "base64"));
  }

  /** done is the last look for errors, then closes the tab. */
  async done() {
    this.ok();
    await this.#chrome.send("Target.closeTarget", { targetId: this.#target });
  }
}

const short = (url = "") => (url.length > 200 ? `${url.slice(0, 200)}…` : url);
const percent = (share) => `${(share * 100).toFixed(1)}%`;

/** seeThrough waits for a picture that's mostly clear with something solid on it. */
async function seeThrough(page, before = async () => {}) {
  let last;
  await waitFor(
    `${page.path} to be see-through with something on it`,
    async () => {
      page.ok();
      await before();
      last = await page.shares();
      return last.clear > 0.5 && last.opaque > 0.001;
    },
    () => ` (last: ${percent(last.clear)} clear, ${percent(last.opaque)} opaque)`,
  );
  return `${percent(last.clear)} clear, ${percent(last.opaque)} opaque`;
}

// "/" is what OBS and the manifest use; "/overlay" is what Castwright makes of
// the documented plugin://spritewright/overlay, URL options and all.
async function avatars(chrome, base) {
  const seen = [];
  for (const path of ["/", "/overlay?scale=4"]) {
    const page = await Page.open(chrome, base, path);
    const count = await page.until(`${CROWD} avatars`, "window.spritewright?.view.count ?? 0", (n) => n >= CROWD);
    const look = await seeThrough(page);
    // Nothing's moved between two looks at the same moment; then someone has.
    // Flying hearts and sparks are always drawn, so this waits for a moment without.
    const changes = `(({ view, scene }) => {
      if (scene.particles.length) return null;
      view.sync(scene);
      const still = view.sync(scene);
      [...scene.avatars.values()][0].x += 100;
      return [still, view.sync(scene)];
    })(window.spritewright)`;
    const [still, moved] = await page.until("a moment with nothing in the air", changes, (got) => got !== null);
    if (still || !moved) throw new Error(`${path}: a frame like the last one ${still ? "is" : "isn't"} drawn, and one that's changed ${moved ? "is" : "isn't"}`);
    await page.done();
    seen.push(`${path} ${count} avatars, ${look}`);
  }
  return seen.join("; ");
}

async function emotes(chrome, base) {
  const page = await Page.open(chrome, base, "/emotes");
  // As the settings page's button does; false until the page's socket is up.
  const fire = async () => {
    const res = await fetch(`${base}/api/test/emotes`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Spritewright": "1" },
      body: JSON.stringify({ preset: "rain", count: 50, text: "" }),
    });
    await res.text();
    return res.ok;
  };
  let drawn = 0;
  const look = await seeThrough(page, async () => {
    // An effect can be over before a slow machine has taken its picture, so
    // set off another whenever nothing's in the air.
    const flying = "window.spritewright?.view.count ?? 0";
    if ((await page.eval(flying)) === 0) await waitFor("an effect to fire", () => (page.ok(), fire()));
    drawn = await page.until("emotes", "window.spritewright?.view.drawn ?? 0", (n) => n > 0);
  });
  // With nothing left in the air it clears the canvas and stops. The demo's chat
  // can set off another at any time, so take each lull as it comes.
  await waitFor(`${page.path} to clear and stop`, async () => {
    page.ok();
    await page.eval("window.spritewright.view.drop()");
    if (await page.eval("window.spritewright.app.ticker.started")) return false;
    const { clear } = await page.shares();
    return clear === 1 && !(await page.eval("window.spritewright.app.ticker.started"));
  });
  // And the next one starts it again.
  await waitFor("an effect after that", async () => (page.ok(), (await page.eval("window.spritewright.view.drawn")) > 0 || (await fire(), false)));
  await page.done();
  return `${drawn} emotes; ${look}; cleared, and started again`;
}

async function settings(chrome, base) {
  const page = await Page.open(chrome, base, "/settings");
  const fields = "document.querySelectorAll('#app form input, #app form select, #app form textarea').length";
  // The page catches its own errors and says so in place of the form.
  const count = await page.until("a form", `document.querySelector("#app > .bad")?.textContent ?? ${fields}`, (got) => {
    if (typeof got === "string") throw new Error(`/settings says: ${got}`);
    return got > 0;
  });
  await page.done();
  return `${count} fields`;
}

async function panel(chrome, base) {
  const page = await Page.open(chrome, base, "/panel");
  // Its own errors land in place of the panel.
  await page.until("the avatars to pick from", `document.querySelector(".instead p")?.textContent ?? document.querySelectorAll(".avatars button").length`, (got) => {
    if (typeof got === "string") throw new Error(`/panel says: ${got}`);
    return got > 0;
  });
  const pressed = (command) => `document.querySelector('[data-command="${command}"][aria-pressed="true"]')?.textContent ?? ""`;
  const picked = pressed("avatar");
  const was = await page.eval(picked);
  await page.eval(`document.querySelector('[data-command="avatar"][aria-pressed="false"]').click()`);
  const now = await page.until("the pick to take", picked, (got) => got !== "" && got !== was);
  // Someone off screen walks on with their pick.
  await page.until("them to be on screen", `document.querySelector(".you p").textContent`, (got) => got === "You're on screen.");
  await page.eval(`[...document.querySelectorAll('[data-command="hat"]')].at(-1).click()`);
  const hat = await page.until("the hat to go on", pressed("hat"), (got) => got !== "" && got !== "No hat");
  await page.done();
  // The hat's drawn on the server, on the overlay's own picture.
  const overlay = await Page.open(chrome, base, "/");
  await overlay.until("the overlay to draw it", `[...(window.spritewright?.view.packs.sheets.entries() ?? [])].some(([k, v]) => k.endsWith("+viking") && v)`, Boolean);
  await overlay.done();
  return `${was} became ${now}, in a ${hat}`;
}

/**
 * twitch stands in for Twitch and the relay: the extension's files under the
 * rules Twitch serves them with, and the demo's panel behind the token.
 */
async function twitch(base) {
  const files = new URL("../overlay/dist/extension/", import.meta.url);
  const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml" };
  const csp = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:";
  const helper = `
    let hear;
    window.Twitch = { ext: {
      onAuthorized: (f) => { hear = f; f({ token: "stranger" }); },
      actions: { requestIdShare: () => hear({ token: "viewer" }) },
    } };`;
  const answer = async (req, res) => {
    const url = new URL(req.url, "http://127.0.0.1");
    if (url.pathname === "/helper.js") return res.setHeader("Content-Type", types[".js"]).end(helper);
    if (url.pathname.startsWith("/ext/")) {
      if (req.headers.authorization !== "Bearer viewer") {
        return res.writeHead(401).end(JSON.stringify({ error: "This needs to know your name.", share: true }));
      }
      const body = req.method === "POST" ? Buffer.concat(await req.toArray()) : undefined;
      const headers = { "Content-Type": "application/json", "X-Spritewright": "1" };
      const got = await fetch(base + url.pathname.replace(/^\/ext/, ""), { method: req.method, headers, body });
      let out = Buffer.from(await got.arrayBuffer());
      if (req.method === "GET" && url.pathname === "/ext/api/panel") {
        const { viewers, as, ...state } = JSON.parse(out); // a relay's has neither
        out = JSON.stringify(state);
      }
      return res.writeHead(got.status, { "Content-Type": got.headers.get("content-type") }).end(out);
    }
    let file = readFileSync(new URL(`.${url.pathname}`, files));
    if (url.pathname.endsWith(".html")) {
      file = file.toString().replace('data-relay=""', `data-relay="http://${req.headers.host}"`);
      file = file.replace("https://extension-files.twitch.tv/helper/v1/twitch-ext.min.js", "/helper.js");
    }
    res.writeHead(200, { "Content-Type": types[extname(url.pathname)], "Content-Security-Policy": csp }).end(file);
  };
  const server = createServer((req, res) => void answer(req, res).catch(() => res.writeHead(404).end()));
  await new Promise((up) => server.listen(0, "127.0.0.1", up));
  cleanups.push(() => (server.closeAllConnections(), server.close()));
  return `http://127.0.0.1:${server.address().port}`;
}

async function extension(chrome, base) {
  const page = await Page.open(chrome, await twitch(base), "/extension.html", "/ext/");
  await page.send("Emulation.setDeviceMetricsOverride", { ...VIEWPORT, width: 318, height: 500 }); // Twitch's panel
  await page.until("being asked to share a name", `document.querySelector(".instead button")?.textContent ?? ""`, (got) => got !== "");
  await page.eval(`document.querySelector(".instead button").click()`);
  await page.until("the avatars to pick from", `document.querySelectorAll(".avatars button").length`, (n) => n > 0);
  const drawn = `document.querySelector(".you canvas").getContext("2d").getImageData(0, 0, 112, 112).data.some((v) => v > 0)`;
  await page.until("their avatar to be drawn", drawn, (got) => got);
  // Twitch's frame doesn't scroll, so the page has to do it inside.
  const [frame, inside] = await page.eval(`[document.documentElement, app].map((e) => e.scrollHeight - e.clientHeight)`);
  if (frame > 0 || inside <= 0) throw new Error(`the frame has ${frame}px to scroll and the page inside it ${inside}px`);
  if (await page.eval(`app.scrollWidth > app.clientWidth`)) throw new Error("it's wider than Twitch's panel");
  // The avatars are what people open it for, so they're up before any scrolling:
  // in the panel, on the video, and in the app with the phone upright or not.
  for (const [width, height] of [[340, 567], [390, 420], [300, 330], [318, 500]]) {
    await page.send("Emulation.setDeviceMetricsOverride", { ...VIEWPORT, width, height });
    const [top, wide] = await page.eval(`[document.querySelector(".avatars canvas").getBoundingClientRect().bottom, app.scrollWidth - app.clientWidth]`);
    if (!(top > 0 && top <= height)) throw new Error(`the first avatar ends ${top}px down a ${width}x${height} frame`);
    if (wide > 0) throw new Error(`it's ${wide}px too wide for ${width}x${height}`);
  }
  // A tab opened from far down the last one starts at its own top.
  await page.eval(`app.scrollTop = app.scrollHeight, document.querySelector("#tab-moves").click()`);
  const open = `[...document.querySelectorAll('[role="tabpanel"]')].filter((e) => e.checkVisibility()).map((e) => e.id).join()`;
  if ((await page.eval(open)) !== "page-moves") throw new Error(`Moves opened ${await page.eval(open)}`);
  const under = await page.eval(`document.querySelector("#page-moves").getBoundingClientRect().top - document.querySelector(".tabs").getBoundingClientRect().bottom`);
  if (under < 0) throw new Error(`Moves starts ${-under}px under the tabs`);
  await page.eval(`document.querySelector('[data-command="jump"]').click()`);
  await page.until("the jump to take", `document.querySelector(".status").textContent`, (got) => got === "Done.");
  await page.until("the jump to count down", `document.querySelector('[data-command="jump"]').textContent`, (got) => /\(\d\)/.test(got));
  if ((await page.eval(open)) !== "page-moves") throw new Error("a press closed the tab it was on");
  // A name like the first streamer's, who saw his break in half.
  await page.eval(`document.querySelector(".you h1").lastChild.textContent = "IamMrCupp"`);
  const lines = (node) => `(() => {
    const range = document.createRange();
    range.selectNodeContents(${node});
    return new Set([...range.getClientRects()].map((box) => Math.round(box.bottom))).size;
  })()`;
  const buttons = ["jump", "dance", "sit"].map((c) => `document.querySelector('[data-command="${c}"]')`);
  for (const node of [`document.querySelector(".you h1").lastChild`, ...buttons]) {
    const n = await page.eval(lines(node));
    if (n !== 1) throw new Error(`${node} takes ${n} lines in Twitch's panel`);
  }
  await page.done();
  const setup = await Page.open(chrome, await twitch(base), "/config.html");
  await setup.until("the setup page", `document.querySelector("h1")?.textContent ?? ""`, (got) => got !== "");
  await setup.done();
  return "shared a name, avatars first at four sizes, and jumped";
}

/** startRelay runs a relay with one channel listed on its front page. */
async function startRelay(binary, dir) {
  const config = join(dir, "relay.json");
  const channels = [{ id: "someone", key_env: "KEY", list_as: "Someone" }];
  const twitch = { client_id: "none", client_secret_env: "SECRET" };
  writeFileSync(config, JSON.stringify({ addr: "127.0.0.1:0", public_url: "http://127.0.0.1", channels, twitch }));
  const env = { ...process.env, KEY: "k".repeat(32), SECRET: "none", SPRITEWRIGHT_SESSION_KEY: "s".repeat(32) };
  const log = [];
  const relay = start(binary, ["relay", "-config", config], log, { env, stdio: ["ignore", "pipe", "pipe"] });
  return waitFor("the relay to start", () => {
    if (relay.state) throw new Error(`the relay ${relay.state}: ${log.join("")}`);
    const at = /listening on (\S+)/.exec(log.join(""))?.[1];
    return at && `http://${at}`;
  });
}

/** front is the relay's front page, under the rules it sends browsers. */
async function front(chrome, base) {
  const page = await Page.open(chrome, base, "/");
  const button = await page.until("the listed channel", `document.querySelector(".listed a")?.getAttribute("href") ?? ""`, (got) => got !== "");
  if (button !== "/c/someone/") throw new Error(`the button goes to ${button}`);
  // The stylesheet's in, and with it the characters: each has a picture and moves.
  const still = `[...document.querySelectorAll(".sprite")].filter((e) => !getComputedStyle(e).backgroundImage.includes("/art/") || !e.getAnimations().length).length`;
  await page.until("the characters", still, (n) => n === 0);
  for (const width of [1280, 768, 320]) {
    await page.send("Emulation.setDeviceMetricsOverride", { ...VIEWPORT, width });
    const wide = await page.eval(`document.documentElement.scrollWidth`);
    if (wide > width) throw new Error(`it's ${wide}px wide in a ${width}px window`);
  }
  await page.done();
  return "one channel listed, and it fits a phone";
}

/** updates restarts spritewright under an open page: the page reloads for a new pack, and not for nothing. */
async function updates(chrome, binary, dir) {
  mkdirSync(dir);
  let { server, base } = await startServer(binary, dir);
  const page = await Page.open(chrome, base, "/overlay");
  const connected = (n) => waitFor(`the overlay to connect ${n} times`, () => page.snapshots >= n, () => ` (${page.snapshots} so far)`);
  const restart = async () => {
    process.kill(-server.pid, "SIGKILL");
    await waitFor("spritewright to stop", () => server.state);
    ({ server } = await startServer(binary, dir, new URL(base).host));
  };
  const same = () => page.eval("window.sameLoad === true");
  await connected(1);
  await page.eval("window.sameLoad = true");
  await restart();
  await connected(2);
  if (!(await same())) throw new Error("a plain restart reloaded the overlay");
  cpSync(join(import.meta.dirname, "../internal/pack/artpacks/mimic"), join(dir, "packs", "added"), { recursive: true });
  await restart();
  await connected(4); // once to find out, once more after reloading
  if (await same()) throw new Error("the overlay didn't reload for a new pack");
  page.problems = []; // it said it couldn't connect while spritewright was down
  await page.until("avatars", "window.spritewright?.view.count ?? 0", (n) => n > 0);
  await page.done();
  return "left alone by a restart, reloaded for a new pack";
}

async function main() {
  const binary = resolve(process.argv[2] ?? "spritewright");
  const program = findChrome();
  const dir = mkdtempSync(join(tmpdir(), "spritewright-browser-"));
  // Registered first, so it runs last: Chrome's still writing until it's dead.
  cleanups.push(() => rmSync(dir, { recursive: true, force: true, maxRetries: 20, retryDelay: 100 }));
  const { server, base } = await startServer(binary, dir);
  const chrome = new Chrome(program, join(dir, "chrome"));
  console.log(`${(await chrome.send("Browser.getVersion")).product}, spritewright -demo ${CROWD} at ${base}`);
  for (const [name, check] of Object.entries({ avatars, emotes, settings, panel, extension })) {
    console.log(`ok    ${name}: ${await check(chrome, base)}`);
  }
  console.log(`ok    front: ${await front(chrome, await startRelay(binary, dir))}`);
  console.log(`ok    updates: ${await updates(chrome, binary, join(dir, "updates"))}`);
  if (server.state) throw new Error(`spritewright ${server.state}`);
}

async function cleanup() {
  while (cleanups.length) await cleanups.pop()();
}

function report(err) {
  console.error(`FAIL  ${err.message}`);
  for (const page of pages) {
    for (const p of page.problems) console.error(`      ${page.path}: ${p}`);
  }
  for (const page of pages) console.error(`\n--- ${page.path} console\n${page.console.slice(-50).join("\n")}`);
  console.error(`\n--- spritewright\n${serverLogs.flat().join("").split("\n").slice(-50).join("\n")}`);
  console.error(`\n--- Chrome\n${chromeLog.join("").split("\n").slice(-50).join("\n")}`);
}

for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
  process.once(signal, () => void cleanup().finally(() => process.exit(1)));
}

try {
  await main();
} catch (err) {
  report(err);
  process.exitCode = 1;
} finally {
  await cleanup();
}
