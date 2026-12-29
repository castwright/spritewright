// The settings page: reads /api/settings, builds a form, saves with PUT.

import { int, lines, packRows, pairs } from "./settingsForm";

interface CommandSpec {
  word: string;
  enabled: boolean;
  level: string;
  user_cooldown: number;
  global_cooldown: number;
}

interface Settings {
  source: { castwright: string; castwright_token_file: string; chatwright: string };
  avatars: {
    spawn: string;
    packs: string[] | null;
    idle_minutes: number;
    max_avatars: number;
    ignore: string[];
    walk_speed: number;
    bubble_seconds: number;
    raid_party: number;
    raid_minutes: number;
    event_effects: Record<string, string>;
    redemptions: Record<string, string>;
  };
  commands: { prefix: string; hide: boolean; commands: Record<string, CommandSpec> };
  emotes: { chat: boolean; chat_cooldown: number; land: boolean; channel: boolean };
  questwright: { url: string; token: string; heroes: number; levels: boolean };
  panel: { url: string; key: string };
}

interface View {
  settings: Settings;
  effects: string[];
  events: string[];
  levels: string[];
  tests: string[];
  emote_presets: string[];
  packs: { id: string; name: string }[];
  source_note?: string;
  questwright_token_set: boolean;
  questwright_status?: string;
  panel_key_set: boolean;
  panel_status?: string;
}

const app = document.getElementById("app")!;
const headers = { "Content-Type": "application/json", "X-Spritewright": "1" };

function el<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Record<string, string> = {}, ...kids: (Node | string)[]) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  e.append(...kids);
  return e;
}

function field(label: string, input: HTMLElement, hint = ""): HTMLLabelElement {
  return el("label", {}, label, input, ...(hint ? [el("span", { class: "hint" }, hint)] : []));
}

function input(name: string, value: string | number, type = "text"): HTMLInputElement {
  return el("input", { name, type, value: String(value) });
}

function select(name: string, value: string, options: string[]): HTMLSelectElement {
  const s = el("select", { name });
  for (const o of options) s.append(el("option", { value: o }, o || "(none)"));
  s.value = value;
  return s;
}

function val(form: HTMLFormElement, name: string): string {
  const e = form.elements.namedItem(name) as HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement | null;
  return e?.value ?? "";
}

function checked(form: HTMLFormElement, name: string): boolean {
  return (form.elements.namedItem(name) as HTMLInputElement | null)?.checked ?? false;
}

function status(node: HTMLElement, kind: "good" | "bad" | "", text: string, list: string[] = []) {
  node.className = `status ${kind}`;
  node.replaceChildren(text);
  if (list.length) node.append(el("ul", {}, ...list.map((l) => el("li", {}, l))));
}

function render(v: View) {
  const s = v.settings;
  const form = el("form");

  // Source
  const src = el("section", {}, el("h2", {}, "Where events come from"));
  if (v.source_note) src.append(el("p", { class: "note" }, v.source_note));
  src.append(
    el("p", { class: "hint" }, "Castwright wins when it's set: under Castwright, Chatwright's chat already comes through the engine."),
    el(
      "div",
      { class: "grid" },
      field("Castwright engine URL", input("castwright", s.source.castwright), "blank for none"),
      field("Plugin token file", input("castwright_token_file", s.source.castwright_token_file)),
      field("Chatwright feed", input("chatwright", s.source.chatwright)),
    ),
  );

  // Avatars
  const av = el(
    "section",
    {},
    el("h2", {}, "Avatars"),
    el(
      "div",
      { class: "grid" },
      field("Who gets an avatar", select("spawn", s.avatars.spawn, ["everyone", "subscribers"])),
      field("Leave after quiet for (minutes)", input("idle_minutes", s.avatars.idle_minutes, "number")),
      field("Most on screen", input("max_avatars", s.avatars.max_avatars, "number")),
      field("Walk speed (px/s)", input("walk_speed", s.avatars.walk_speed, "number")),
      field("Bubble time (seconds)", input("bubble_seconds", s.avatars.bubble_seconds, "number"), "longer messages get a little more"),
      field("Raid party size", input("raid_party", s.avatars.raid_party, "number")),
      field("Raid party stays (minutes)", input("raid_minutes", s.avatars.raid_minutes, "number")),
    ),
    el("p", {}),
    field("Never give these chatters an avatar", el("textarea", { name: "ignore" }, s.avatars.ignore.join("\n")), "one login or name per line — bots, mostly"),
  );

  // Sprite packs
  const packs = packRows(v.packs, s.avatars.packs ?? []).map((p) => ({ id: p.id, label: p.label, box: Object.assign(input(`pack:${p.id}`, "", "checkbox"), { checked: p.on }) }));
  const pk = el(
    "section",
    {},
    el("h2", {}, "Sprite packs"),
    el("p", { class: "hint" }, "Viewers get an avatar from any pack that's ticked, and !avatar offers them all. With none ticked, it's the default pack."),
    el("div", { class: "grid" }, ...packs.map((p) => el("label", { class: "check" }, p.box, p.label))),
    el("p", {}),
    el("p", { class: "hint" }, "Turn a pack off and anyone wearing it changes right away. Turn it back on and saved picks from it return. A new pack folder shows up here after a restart."),
  );

  // Event effects
  const fx = el("section", {}, el("h2", {}, "Stream events"), el("p", { class: "hint" }, "The effect each event plays on the viewer's avatar. These come from Castwright, or from Chatwright 2.2 or later. A hero's level up comes from Questwright."));
  const fxGrid = el("div", { class: "grid" });
  for (const ev of v.events) {
    fxGrid.append(field(ev.replace(/_/g, " "), select(`fx:${ev}`, s.avatars.event_effects[ev] ?? "", ["", ...v.effects])));
  }
  fx.append(fxGrid);

  // Redemptions
  const rd = el(
    "section",
    {},
    el("h2", {}, "Channel-point rewards"),
    el("p", { class: "hint" }, "Map a reward's title to what happens to the redeemer's avatar."),
  );
  const rdTable = el("table", {}, el("tr", {}, el("th", {}, "Reward title"), el("th", {}, "Does"), el("th", {}, "")));
  const actions = ["jump", "attack", "dance", "sit", ...v.effects];
  const addRow = (title = "", action = "jump") => {
    const del = el("button", { type: "button" }, "Remove");
    const row = el("tr", { class: "redemption" }, el("td", {}, input("rd-title", title)), el("td", {}, select("rd-action", action, actions)), el("td", {}, del));
    del.onclick = () => row.remove();
    rdTable.append(row);
  };
  for (const [t, a] of Object.entries(s.avatars.redemptions)) addRow(t, a);
  const add = el("button", { type: "button" }, "Add a reward");
  add.onclick = () => addRow();
  rd.append(rdTable, el("p", {}), add);

  // Commands
  const cm = el(
    "section",
    {},
    el("h2", {}, "Chat commands"),
    el(
      "div",
      { class: "grid" },
      field("Prefix", input("prefix", s.commands.prefix)),
      el("label", { class: "check" }, Object.assign(input("hide", "", "checkbox"), { checked: s.commands.hide }), "Keep command messages out of bubbles"),
    ),
    el("p", {}),
  );
  const cmTable = el(
    "table",
    {},
    el("tr", {}, ...["Command", "On", "Typed as", "Who", "Each (s)", "Everyone (s)"].map((h) => el("th", {}, h))),
  );
  for (const id of Object.keys(s.commands.commands).sort()) {
    const c = s.commands.commands[id]!;
    cmTable.append(
      el(
        "tr",
        {},
        el("td", {}, id),
        el("td", {}, Object.assign(input(`cmd:${id}:enabled`, "", "checkbox"), { checked: c.enabled })),
        el("td", {}, input(`cmd:${id}:word`, c.word)),
        el("td", {}, select(`cmd:${id}:level`, c.level, v.levels)),
        el("td", {}, input(`cmd:${id}:user`, c.user_cooldown, "number")),
        el("td", {}, input(`cmd:${id}:global`, c.global_cooldown, "number")),
      ),
    );
  }
  cm.append(cmTable, el("p", { class: "hint" }, "Moderators and the broadcaster skip cooldowns."));

  // Emotes
  const emo = el(
    "section",
    {},
    el("h2", {}, "Emote effects"),
    el("p", { class: "hint" }, "Plays on the ", el("a", { href: "./emotes", target: "_blank" }, "/emotes"), " page. Chatters on the \"Never give these chatters an avatar\" list don't set it off."),
    el(
      "div",
      { class: "grid" },
      el("label", { class: "check" }, Object.assign(input("emotes_land", "", "checkbox"), { checked: s.emotes.land }), "Emotes land on the bottom edge and pile up for a few seconds"),
      el("label", { class: "check" }, Object.assign(input("emotes_channel", "", "checkbox"), { checked: s.emotes.channel }), "Use your channel's own emotes until chat has sent enough"),
      el("label", { class: "check" }, Object.assign(input("emotes_chat", "", "checkbox"), { checked: s.emotes.chat }), "Emotes in chat set off a small burst"),
      field("Wait between bursts (seconds)", input("emotes_chat_cooldown", s.emotes.chat_cooldown, "number")),
    ),
  );

  // Questwright
  const token = input("qw_token", "", "password");
  token.autocomplete = "off";
  token.placeholder = v.questwright_token_set ? "saved — leave blank to keep it" : "";
  const qw = el(
    "section",
    {},
    el("h2", {}, "Questwright heroes"),
    el("p", { class: "hint" }, "Chatters who play Questwright look like their hero, and heroes who aren't chatting walk on too."),
    ...(v.questwright_status ? [el("p", { class: "note" }, v.questwright_status)] : []),
    el(
      "div",
      { class: "grid" },
      field("World address", input("qw_url", s.questwright.url), "like http://localhost:8080/w/default — blank for off"),
      field("Stream token", token, "never shown again once it's saved"),
      field("Most heroes who aren't chatting", input("qw_heroes", s.questwright.heroes, "number"), "chatters get their spots first"),
      el("label", { class: "check" }, Object.assign(input("qw_levels", "", "checkbox"), { checked: s.questwright.levels }), "Show levels on name tags"),
    ),
    el("p", { class: "hint" }, "Questwright's leaderboard is public. A level next to someone's chat name can give away which hero is theirs."),
  );

  // Viewer panel
  const key = input("panel_key", "", "password");
  key.autocomplete = "off";
  key.placeholder = v.panel_key_set ? "saved — leave blank to keep it" : "";
  const pn = el(
    "section",
    {},
    el("h2", {}, "Viewer panel"),
    el("p", { class: "hint" }, "Lets viewers change their avatar from a web page instead of typing. It needs a relay on the internet; ", el("a", { href: "./panel", target: "_blank" }, "try the panel here"), " first without one."),
    ...(v.panel_status ? [el("p", { class: "note" }, v.panel_status)] : []),
    el(
      "div",
      { class: "grid" },
      field("Panel address", input("panel_url", s.panel.url), "like https://avatars.example.com/c/yourchannel — blank for off"),
      field("Channel key", key, "never shown again once it's saved"),
    ),
  );

  // Tests
  const testStatus = el("p", { class: "status" });
  const tests = el("section", {}, el("h2", {}, "Try it"), el("p", { class: "hint" }, "Sends a fake event to the overlay, from a made-up test viewer."));
  const row = el("div", { class: "row" });
  for (const kind of v.tests) {
    const b = el("button", { type: "button" }, kind === "chat" ? "Chat line" : kind);
    b.onclick = async () => {
      const r = await fetch("./api/test", { method: "POST", headers, body: JSON.stringify({ kind }) });
      status(testStatus, r.ok ? "good" : "bad", r.ok ? `Sent a test ${kind}.` : `Couldn't send it: ${(await r.json()).errors?.join("; ")}`);
    };
    row.append(b);
  }
  tests.append(row, testStatus);

  // Emote effects
  const emStatus = el("p", { class: "status" });
  const emCount = input("em-count", 5, "number");
  emCount.min = "1";
  const emText = input("em-text", "GG");
  emText.maxLength = 16;
  const emRow = el("div", { class: "row" });
  for (const preset of v.emote_presets) {
    const b = el("button", { type: "button" }, preset);
    b.onclick = async () => {
      const body = JSON.stringify({ preset, count: int(emCount.value, 1), text: emText.value });
      const r = await fetch("./api/test/emotes", { method: "POST", headers, body });
      status(emStatus, r.ok ? "good" : "bad", r.ok ? `Sent ${preset}.` : `Couldn't send it: ${(await r.json()).errors?.join("; ")}`);
    };
    emRow.append(b);
  }
  const em = el(
    "section",
    {},
    el("h2", {}, "Try the emote effects"),
    el("p", { class: "hint" }, "Plays on the ", el("a", { href: "./emotes", target: "_blank" }, "/emotes"), " page, using emotes chat has sent since spritewright started, then your channel's own — or plain shapes if there are none."),
    el(
      "div",
      { class: "grid" },
      field("How big a moment", emCount, "gifts, bits or raiders: more means bigger and longer"),
      field("Text for spell", emText, "up to 16 letters and numbers"),
    ),
    el("p", {}),
    emRow,
    emStatus,
  );

  // Save
  const saveStatus = el("div", { class: "status" });
  const save = el("button", { type: "submit", class: "primary" }, "Save");
  const bar = el("div", { class: "savebar" }, save, saveStatus);

  form.append(src, av, pk, fx, rd, cm, emo, qw, pn, bar);
  form.onsubmit = async (e) => {
    e.preventDefault();
    const next: Settings = structuredClone(s);
    next.source = { castwright: val(form, "castwright").trim(), castwright_token_file: val(form, "castwright_token_file").trim(), chatwright: val(form, "chatwright").trim() };
    const a = next.avatars;
    a.spawn = val(form, "spawn");
    a.packs = packs.filter((p) => p.box.checked).map((p) => p.id);
    a.idle_minutes = int(val(form, "idle_minutes"), a.idle_minutes);
    a.max_avatars = int(val(form, "max_avatars"), a.max_avatars);
    a.walk_speed = int(val(form, "walk_speed"), a.walk_speed);
    a.bubble_seconds = int(val(form, "bubble_seconds"), a.bubble_seconds);
    a.raid_party = int(val(form, "raid_party"), a.raid_party);
    a.raid_minutes = int(val(form, "raid_minutes"), a.raid_minutes);
    a.ignore = lines(val(form, "ignore"));
    for (const ev of v.events) a.event_effects[ev] = val(form, `fx:${ev}`);
    a.redemptions = pairs(
      [...rdTable.querySelectorAll<HTMLTableRowElement>("tr.redemption")].map((tr) => [
        tr.querySelector<HTMLInputElement>("input")!.value,
        tr.querySelector<HTMLSelectElement>("select")!.value,
      ]),
    );
    next.commands.prefix = val(form, "prefix").trim();
    next.commands.hide = checked(form, "hide");
    for (const id of Object.keys(next.commands.commands)) {
      const c = next.commands.commands[id]!;
      c.enabled = checked(form, `cmd:${id}:enabled`);
      c.word = val(form, `cmd:${id}:word`).trim();
      c.level = val(form, `cmd:${id}:level`);
      c.user_cooldown = int(val(form, `cmd:${id}:user`), c.user_cooldown);
      c.global_cooldown = int(val(form, `cmd:${id}:global`), c.global_cooldown);
    }
    next.emotes.land = checked(form, "emotes_land");
    next.emotes.channel = checked(form, "emotes_channel");
    next.emotes.chat = checked(form, "emotes_chat");
    next.emotes.chat_cooldown = int(val(form, "emotes_chat_cooldown"), next.emotes.chat_cooldown);
    next.questwright = {
      url: val(form, "qw_url").trim(),
      token: token.value.trim(),
      heroes: int(val(form, "qw_heroes"), next.questwright.heroes),
      levels: checked(form, "qw_levels"),
    };
    next.panel = { url: val(form, "panel_url").trim(), key: key.value.trim() };
    save.disabled = true;
    try {
      const r = await fetch("./api/settings", { method: "PUT", headers, body: JSON.stringify(next) });
      const body = await r.json();
      if (r.ok) {
        const hasToken = next.questwright.url !== "";
        next.questwright.token = "";
        const hasKey = next.panel.url !== "";
        next.panel.key = "";
        Object.assign(s, next);
        token.value = "";
        token.placeholder = hasToken ? "saved — leave blank to keep it" : "";
        key.value = "";
        key.placeholder = hasKey ? "saved — leave blank to keep it" : "";
        status(saveStatus, "good", "Saved. It's live.");
      } else {
        status(saveStatus, "bad", "Not saved:", body.errors ?? []);
      }
    } catch (err) {
      status(saveStatus, "bad", `Not saved: ${String(err)}`);
    } finally {
      save.disabled = false;
    }
  };

  app.replaceChildren(form, tests, em);
}

fetch("./api/settings")
  .then((r) => r.json() as Promise<View>)
  .then(render)
  .catch((err) => app.replaceChildren(el("p", { class: "status bad" }, `Couldn't load the settings: ${String(err)}`)));
