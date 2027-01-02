// The viewer panel: pick an avatar and a colour, and press buttons for the chat
// commands. Every address is relative, so the page works wherever it's served.
// As a Twitch extension (extension.html) it's the same page, and twitch.ts does
// the asking.

import slime from "./icon.png";
import { type Pack, type State, cooling, drawn, fit, key, left, note } from "./panelModel";
import { HAT_ROOM, hatSheet, wearing } from "./hats";
import { type Twitch, onTwitch } from "./twitch";

const app = document.getElementById("app")!;
const headers = { "Content-Type": "application/json", "X-Spritewright": "1" };
const relay = app.dataset.relay; // only the extension has one
const header = document.querySelector("header");
if (header) header.hidden = !/\/c\/[^/]+\/$/.test(location.pathname); // the streamer's own copy has no front page to go back to
// People come and go, and chat changes looks too. Twitch loads the extension for
// everyone on the channel, wanting it or not, so there it asks less.
const REFRESH = relay === undefined ? 10_000 : 30_000;
const SIDE = 112; // canvas pixels
const CHECK = 3_000; // while a code waits to be typed

const ONLY: Record<string, string> = { subscriber: "subscribers and members", vip: "VIPs and moderators", moderator: "moderators", broadcaster: "the streamer" };
const LABELS: Record<string, string> = { jump: "Jump", dance: "Dance", sit: "Sit / stand", hug: "Hug", attack: "Attack" };

let state: State;
let shown = ""; // the last state drawn, so the same one again changes nothing
let as = ""; // whoever the streamer is trying it as; a viewer's page has no say
const used = new Map<string, number>();
let code: { type: string; until: number } | null = null; // on show, waiting to be typed in chat
let codes = 0; // asked for so far, so a slow refresh can't draw over one
let first = true; // nothing's been drawn yet
let twitch: Twitch | null = null;
let inView = relay === undefined; // the extension hears whether it's scrolled into view
let heard = relay === undefined; // and has to wait for Twitch's first token
let unshared = false; // Twitch won't say who they are until they agree
let tab = ""; // the one they have open; the first there is until they choose
let why = ""; // what the page says instead of the panel

const status = el("p", { class: "status", role: "status" });
const body = el("div");

function el<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Record<string, string> = {}, ...kids: (Node | string)[]) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  e.append(...kids);
  return e;
}

function say(text: string, kind: "good" | "bad" | "" = "") {
  status.className = `status ${kind}`;
  status.textContent = text;
}

/** ask fetches one of the panel's addresses, wherever the panel is. */
const ask = (path: string, init?: RequestInit): Promise<Response> => (twitch ? twitch.ask(path, init) : fetch(`./${path}`, init));
const address = () => `api/panel${as ? `?as=${encodeURIComponent(as)}` : ""}`;

// Sheets are kept: the picker's redrawn on every change.
const sheets = new Map<string, Promise<ImageBitmap>>();

function sheet(pack: string, file: string): Promise<ImageBitmap> {
  const src = `packs/${encodeURIComponent(pack)}/${file.split("/").map(encodeURIComponent).join("/")}`;
  let got = sheets.get(src);
  if (!got) {
    // Not an <img>: that can't send the extension's token.
    got = ask(src).then(async (r) => {
      if (!r.ok) throw new Error(`${src}: ${r.status}`);
      return createImageBitmap(await r.blob());
    });
    got.catch(() => sheets.delete(src)); // so the next redraw tries again
    sheets.set(src, got);
  }
  return got;
}

/** picture is an avatar's first idle frame, cropped to what's drawn. */
function picture(pack: Pack | undefined, sprite: string): HTMLCanvasElement {
  const canvas = el("canvas", { "aria-hidden": "true" });
  canvas.width = canvas.height = SIDE;
  const { id, hat } = wearing(sprite);
  const plain = pack?.avatars.find((a) => a.id === id)?.sheet;
  if (!pack || !plain) return canvas;
  void sheet(pack.id, hatSheet(plain, hat))
    .then((img) => {
      const width = pack.frame.width;
      const height = pack.frame.height + (hat ? HAT_ROOM : 0);
      const frame = new OffscreenCanvas(width, height);
      const ink = frame.getContext("2d", { willReadFrequently: true })!;
      ink.drawImage(img, 0, pack.idle.row * height, width, height, 0, 0, width, height);
      const from = drawn(ink.getImageData(0, 0, width, height).data, width, height);
      const to = fit(from, SIDE);
      const out = canvas.getContext("2d")!;
      out.imageSmoothingEnabled = false;
      out.drawImage(frame, from.x, from.y, from.width, from.height, to.x, to.y, to.width, to.height);
    })
    .catch(() => (shown = "")); // the name's still there to pick by; the next refresh tries again
  return canvas;
}

async function run(command: string, arg = "", done = "Done.") {
  say("");
  try {
    const r = await ask(address(), { method: "POST", headers, body: JSON.stringify({ command, arg }) });
    if (!r.ok) {
      say((await r.json()).error ?? "That didn't work.", "bad");
      return;
    }
    used.set(command, Date.now());
    say(done, "good");
    await load();
  } catch {
    say("Can't reach the stream. Chat commands still work.", "bad");
  }
}

/** button runs a command, and counts down while it can't be used again. */
function button(command: string, arg: () => string, ...kids: (Node | string)[]) {
  const b = el("button", { type: "button", "data-command": command }, ...kids);
  b.onclick = () => void run(command, arg());
  return b;
}

function tick() {
  const now = Date.now();
  for (const b of body.querySelectorAll<HTMLButtonElement>("button[data-command]")) {
    const id = b.dataset.command!;
    const left = cooling(used.get(id), state.commands.find((c) => c.id === id)?.cooldown ?? 0, now);
    b.disabled = left > 0;
    if (LABELS[id]) b.textContent = left > 0 ? `${LABELS[id]} (${left})` : LABELS[id];
  }
  // Pictures and colours have no words of their own to count down in.
  for (const s of body.querySelectorAll<HTMLElement>("[data-wait]")) {
    const id = s.dataset.wait!;
    const left = cooling(used.get(id), state.commands.find((c) => c.id === id)?.cooldown ?? 0, now);
    s.textContent = left > 0 ? `Again in ${left} s` : "";
  }
}

/** heading is one for things to pick, with room to say how long until the next pick. */
const heading = (text: string, command: string) => el("h2", {}, text, el("span", { "data-wait": command }));

/** tabs are the sections behind one row of buttons, so nobody scrolls past the hats to get to the avatars. */
function tabs(all: [id: string, name: string, kids: Node[]][]): Node[] {
  const has = all.filter(([, , kids]) => kids.length);
  if (has.length < 2) return has.flatMap(([, , kids]) => kids);
  const bar = el("div", { class: "tabs", role: "tablist", "aria-label": "What to change" });
  const pages = has.map(([id, name, kids]) => {
    const b = el("button", { type: "button", role: "tab", id: `tab-${id}`, "aria-controls": `page-${id}` }, name);
    b.onclick = () => open(id);
    bar.append(b);
    return el("section", { role: "tabpanel", id: `page-${id}`, "aria-labelledby": b.id }, ...kids);
  });
  const show = (id: string) =>
    has.forEach(([other], i) => {
      const b = bar.children[i] as HTMLButtonElement;
      b.setAttribute("aria-selected", String(other === id));
      b.tabIndex = other === id ? 0 : -1;
      pages[i]!.hidden = other !== id;
    });
  const open = (id: string) => {
    tab = id;
    say("");
    show(id);
    // The bar sticks to the top: a new tab starts at its own, not as far down as the last one was.
    const top = pages.find((p) => !p.hidden)!;
    if (top.getBoundingClientRect().top < bar.getBoundingClientRect().bottom) top.scrollIntoView();
  };
  bar.onkeydown = (e) => {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!step) return;
    const at = (has.findIndex(([id]) => id === tab) + step + has.length) % has.length;
    open(has[at]![0]);
    (bar.children[at] as HTMLElement).focus();
  };
  if (!has.some(([id]) => id === tab)) tab = has[0]![0]; // theirs went away: a hero has no hats
  show(tab);
  return [bar, ...pages];
}

function render() {
  const { you, packs, people, colors, hero } = state;
  const own = () => picture(packs.find((p) => p.id === you.pack), you.sprite);
  const face = (p: Pack) => picture(p, p.avatars[0]?.id ?? "");
  const can = new Set(state.commands.map((c) => c.id));
  const kids: Node[] = [];
  const avatar: Node[] = [];
  const hat: Node[] = [];
  const color: Node[] = [];
  const doing: Node[] = [];

  if (state.viewers && state.as) {
    const pick = el("select", { "aria-label": "Try it as" });
    for (const v of state.viewers) pick.append(el("option", { value: key(v) }, `${v.name} (${v.platform})`));
    pick.value = key(state.as);
    pick.onchange = () => {
      as = pick.value;
      used.clear();
      say("");
      void load();
    };
    kids.push(el("div", { class: "as" }, el("h2", {}, "Trying it out as"), pick, el("p", {}, "Only you see this box. It's here because the page is open on the streaming machine.")));
  }

  const name = el("h1");
  if (you.color) {
    const dot = el("span", { class: "swatch" });
    dot.style.background = you.color;
    name.append(dot);
  }
  name.append(you.name);
  kids.push(el("section", { class: "you" }, you.hero && hero ? face(hero) : own(), el("div", {}, name, el("p", {}, note(you, hero)))));

  if (can.has("avatar") && hero) {
    const as = button("avatar", () => "hero", face(hero), "Questwright hero");
    const mine = button("avatar", () => "own", own(), "Spritewright avatar");
    as.setAttribute("aria-pressed", String(you.hero));
    mine.setAttribute("aria-pressed", String(!you.hero));
    avatar.push(heading("Show up as", "avatar"), el("div", { class: "avatars either" }, as, mine));
  }

  const moves = ["jump", "dance", "sit"].filter((c) => can.has(c));
  const aimed = ["hug", "attack"].filter((c) => can.has(c));
  if (moves.length || aimed.length) doing.push(el("h2", {}, "Do something"));
  if (moves.length) doing.push(el("div", { class: "row" }, ...moves.map((c) => button(c, () => "", LABELS[c]!))));
  if (aimed.length) {
    if (people.length) {
      const who = el("select", { "aria-label": "Who to hug or attack", id: "who" });
      for (const p of people) who.append(el("option", { value: p.id }, p.name));
      const was = document.querySelector<HTMLSelectElement>("#who")?.value;
      if (people.some((p) => p.id === was)) who.value = was!;
      doing.push(el("div", { class: "aim" }, who, ...aimed.map((c) => button(c, () => who.value, LABELS[c]!))));
    } else {
      doing.push(el("p", {}, "Nobody else is on screen to hug or attack."));
    }
  }

  if (can.has("color")) {
    const row = el("div", { class: "colors" });
    for (const c of colors) {
      const b = button("color", () => c.value);
      b.style.background = c.value;
      b.title = c.name;
      b.setAttribute("aria-label", c.name);
      b.setAttribute("aria-pressed", String(you.color === c.value));
      row.append(b);
    }
    const own = el("input", { type: "color", "aria-label": "Any colour", value: /^#[0-9a-f]{6}$/i.test(you.color) ? you.color : "#ffffff" });
    own.onchange = () => void run("color", own.value);
    row.append(own);
    color.push(heading("Name tag colour", "color"), row);
  }

  const on = wearing(you.sprite);
  const pack = packs.find((p) => p.id === you.pack);
  if (can.has("hat") && !you.hero && state.hats?.length && pack?.avatars.find((a) => a.id === on.id)?.hat) {
    const grid = el("div", { class: "avatars" });
    for (const h of [{ id: "", name: "No hat" }, ...state.hats]) {
      const b = button("hat", () => h.id || "off", picture(pack, h.id ? `${on.id}+${h.id}` : on.id), h.name);
      b.setAttribute("aria-pressed", String(on.hat === h.id));
      grid.append(b);
    }
    hat.push(heading("Hat", "hat"), grid);
  }

  if (can.has("avatar")) {
    for (const p of packs) {
      const grid = el("div", { class: "avatars" });
      for (const a of p.avatars) {
        const b = button("avatar", () => `${p.id}/${a.id}`, picture(p, a.id), a.name);
        b.setAttribute("aria-pressed", String(!you.hero && you.pack === p.id && on.id === a.id));
        grid.append(b);
      }
      avatar.push(heading(packs.length > 1 ? p.name : "Your avatar", "avatar"), grid);
    }
  }

  kids.push(
    ...tabs([
      ["avatar", "Avatar", avatar],
      ["hat", "Hat", hat],
      ["color", "Colour", color],
      ["moves", "Moves", doing],
    ]),
  );

  const last = el("div", { class: "out" });
  if (you.saved) {
    const forget = el("button", { type: "button" }, "Delete what's saved about me");
    let sure = false;
    forget.onclick = () => {
      if (sure) return void run("forget", "", "Deleted. Chat or press something and you start fresh.");
      sure = true;
      forget.textContent = "Press again to delete";
      say(""); // the status line sticks to the bottom, right over the button
      const warning = el("p", { role: "alert" }, "This deletes your avatar, your colour and when you were here, and takes you off the screen.");
      last.append(warning);
      warning.scrollIntoView({ block: "nearest" });
    };
    last.append(forget);
  }
  // On Twitch, taking it back is in Twitch's own menu.
  if (!state.viewers && !twitch) {
    const out = el("button", { type: "button" }, "Sign out");
    out.onclick = () => void signOut().catch(() => say("Couldn't sign you out. Try again.", "bad"));
    last.append(out);
  }
  if (last.hasChildNodes()) kids.push(last);

  // Redrawing under someone's keyboard would lose their place.
  const at = [...body.querySelectorAll<HTMLElement>("button, select, input")].indexOf(document.activeElement as HTMLElement);
  body.replaceChildren(...kids);
  if (at >= 0) body.querySelectorAll<HTMLElement>("button, select, input")[at]?.focus({ preventScroll: true });
  tick();
}

/** waiting is a slime standing at the bottom of a page that isn't the panel yet. */
const waiting = () => el("img", { class: "waiting", src: slime, alt: "" });

/** instead shows why there's no panel, with a way to sign in when that's why. */
function instead(text: string, signIn?: string, share = false) {
  if (why === text) return; // and whatever the status line's saying stays readable
  why = text;
  shown = "";
  say("");
  const kids: Node[] = [el("h1", {}, "Your avatar"), el("p", {}, text)];
  if (share) {
    const agree = el("button", { type: "button", class: "button" }, "Share my Twitch name");
    agree.onclick = () => twitch?.share();
    kids.push(agree, el("p", { class: "small" }, "Twitch asks you to confirm. You can take it back there at any time."));
  }
  if (signIn) {
    const chat = el("button", { type: "button" }, "Sign in from chat");
    chat.onclick = () => void newCode();
    kids.push(
      el("a", { class: "button", href: signIn }, "Sign in with Twitch"),
      el("p", { class: "small" }, "It only tells this page who you are, and it can't post anything. You stay signed in for a week."),
      el("h2", {}, "Watching on YouTube?"),
      chat,
      el("p", { class: "small" }, "You get a code to type in the stream's chat. It works on Twitch too."),
    );
  }
  app.replaceChildren(el("section", { class: "instead" }, ...kids, status, waiting()));
}

/** newCode swaps the sign-in page for a code to type in chat. */
async function newCode() {
  say("");
  codes++;
  try {
    const r = await fetch("./api/code", { method: "POST", headers });
    const got = await r.json();
    if (!r.ok) {
      say(got.error ?? "That didn't work.", "bad");
      return;
    }
    showCode(got);
  } catch {
    say("Can't reach the stream. Try again.", "bad");
  }
}

function showCode({ type, level, for: seconds }: { type: string; level?: string; for: number }) {
  code = { type, until: Date.now() + seconds * 1000 };
  why = "";
  const copy = el("button", { type: "button" }, "Copy");
  copy.onclick = () =>
    void navigator.clipboard.writeText(type).then(
      () => (copy.textContent = "Copied"),
      () => say("Couldn't copy it. Type it instead.", "bad"),
    );
  const back = el("button", { type: "button" }, "Go back");
  back.onclick = () => {
    code = null;
    void load().catch(() => {});
  };
  app.replaceChildren(
    el(
      "section",
      { class: "instead" },
      el("h1", {}, "Type this in the stream's chat"),
      el("p", { class: "code" }, type),
      el("div", { class: "row" }, copy, back),
      ...(ONLY[level ?? ""] ? [el("p", {}, `Only ${ONLY[level!]} can sign in this way here.`)] : []),
      el("p", {}, "This page signs you in once your message shows up. Chat can run a few seconds behind."),
      el("p", { class: "small left" }),
      status,
      waiting(),
    ),
  );
  countDown();
}

function countDown() {
  const at = app.querySelector(".left");
  if (code && at) at.textContent = left(code.until, Date.now());
}

/** checkCode asks whether the code's been typed yet. */
async function checkCode() {
  if (!code || document.hidden) return; // coming back to the page asks at once
  const mine = code;
  const r = await fetch("./api/code", { headers });
  const got = await r.json();
  if (code !== mine) return; // they went back, or got another
  if (r.ok && got.signed_in) {
    code = null;
    say("");
    await load();
    // Someone else could have typed it first.
    if (body.isConnected) say(`Signed in as ${state.you.name}. Not you? Sign out and get a new code.`, "good");
  } else if (r.status === 410 || Date.now() > mine.until) {
    code = null;
    await load();
    say("That code ran out. Get a new one.", "bad");
  } else {
    // Signed out and waiting is normal; anything else might pass.
    say(r.ok || r.status === 429 ? "" : (got.error ?? ""), "bad");
  }
}

async function signOut() {
  await fetch("/logout", { method: "POST", headers });
  await load();
}

/** resume picks up a code that was on show before the page was reloaded: a phone can do that while they're in the chat app. */
async function resume(): Promise<boolean> {
  const r = await fetch("./api/code", { headers });
  if (!r.ok) return false;
  const got = await r.json();
  if (got.signed_in) await load();
  else showCode(got);
  return true;
}

async function load() {
  const before = codes;
  const r = await ask(address(), { headers });
  const got = await r.json();
  if (code || codes !== before) return; // they've asked for a code since
  const opening = first;
  first = false;
  if (opening && r.status === 401 && got.sign_in && (await resume().catch(() => false))) return;
  if (!r.ok) {
    // Slowed down or too slow once: what's on the page is still right.
    if (body.isConnected && (r.status === 429 || r.status === 504)) return;
    instead(got.error ?? got.errors?.join("; ") ?? r.statusText, got.sign_in, got.share);
    unshared = !!got.share;
    return;
  }
  if (!body.isConnected) app.replaceChildren(body, status);
  why = "";
  const text = JSON.stringify(got);
  if (text === shown) return;
  shown = text;
  state = got as State;
  render();
}

const refresh = () => {
  if (document.hidden || !inView || !heard || unshared) return; // a tab nobody's looking at asks for nothing
  if (code) void checkCode().catch(() => {});
  else void load().catch(() => {});
};

const failed = (err: Error) => instead(`Couldn't load the panel: ${err.message}`);

if (relay === undefined) {
  void load().catch(failed);
} else {
  try {
    const look = () => {
      if (heard && inView) void load().catch((err: Error) => first && failed(err));
    };
    twitch = onTwitch(relay, () => {
      heard = true;
      unshared = false; // the new token may say
      look();
    });
    new IntersectionObserver(([seen]) => {
      inView = !!seen?.isIntersecting;
      look();
    }).observe(app);
    setTimeout(() => heard || instead("Twitch hasn't answered. This page only works on Twitch."), 15_000);
  } catch (err) {
    failed(err as Error);
  }
}
setInterval(refresh, REFRESH);
document.addEventListener("visibilitychange", refresh);
setInterval(() => void checkCode().catch(() => {}), CHECK);
setInterval(() => (body.isConnected ? tick() : countDown()), 250);
