# spritewright

[![CI](https://github.com/castwright/spritewright/actions/workflows/ci.yml/badge.svg)](https://github.com/castwright/spritewright/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/castwright/spritewright?display_name=tag&sort=semver)](https://github.com/castwright/spritewright/releases)
[![License: AGPL-3.0](https://img.shields.io/github/license/castwright/spritewright)](LICENSE)
[![Language: Go](https://img.shields.io/badge/language-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Patreon](https://img.shields.io/badge/Patreon-IamMrCupp-F96854?logo=patreon&logoColor=white)](https://www.patreon.com/IamMrCupp)
[![Ko-fi](https://img.shields.io/badge/Ko--fi-IamMrCupp-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/IamMrCupp)
[![Buy Me a Coffee](https://img.shields.io/badge/Buy%20Me%20a%20Coffee-IamMrCupp-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/IamMrCupp)

Open-source chat avatars overlay for streamers — a Linux-friendly Stream Avatars replacement for OBS and Castwright

## Getting started

Download a release, run it, add `http://127.0.0.1:3232/` to OBS as a browser source — or drop it into Castwright as a plugin. The whole walk-through, including the Linux systemd unit, is [docs/setup.md](docs/setup.md).

## Building

You need Go 1.27+ and Node 22+.

```bash
make build      # builds the overlay, then the Go binary
./spritewright  # serves the overlay at http://127.0.0.1:3232/
```

The binary embeds the overlay page, so build the overlay first. Plain `go build` works without it, but the page then says it isn't built.

`make test` runs the Go and overlay tests.

Add `http://127.0.0.1:3232/` to OBS as a browser source. The background is transparent. It's loopback-only by default; `-addr` changes that.

## Settings

Open `http://127.0.0.1:3232/settings`. Everything there applies the moment you save — who gets an avatar, how long they stay, the cap, which effect each stream event plays, channel-point rewards, the chat commands, even where events come from — with no restart. The buttons at the bottom send a fake chat line, follow, sub, cheer, raid or redemption so you can see it on the overlay before you go live.

Settings live in `config.json` next to the binary (`-config` moves it). The page only takes changes from this machine, from itself: other sites, other computers and anything behind a proxy get turned away. Command-line flags, or Castwright starting spritewright as a plugin, decide the source over the settings file, and the page says so.

## The overlay

Add `http://127.0.0.1:3232/` as a browser source, as wide as your canvas and as tall as you want avatars to be able to jump and talk — the bottom 300 px of a 1920×1080 scene is plenty. Under Castwright it's `plugin://spritewright/overlay`.

The URL takes a few options:

| Option | Default | |
|---|---|---|
| `scale` | `3` | how many screen pixels per sprite pixel, 1–10 |
| `ground` | `8` | where the ground line is, in pixels up from the bottom |
| `names` | on | `names=0` hides name tags |
| `bubbles` | on | `bubbles=0` hides chat bubbles |
| `stats` | off | `stats=1` shows the frame rate — see [Try it without chat](#try-it-without-chat) |

So `http://127.0.0.1:3232/?scale=4&ground=40` draws bigger avatars standing a little higher.

## Try it without chat

```bash
./spritewright -demo 20
```

That's 20 made-up chatters (up to 300) — they talk, use the chat commands, follow, sub, cheer and raid, and the bigger moments set off effects on `/emotes`. Nothing real is involved: it doesn't read Castwright, Chatwright or Questwright, doesn't open the viewer database, and fetches nothing. Everyone fits and stays, whatever your cap and quiet time say, and `config.json` isn't changed. It won't run with `-castwright` or `-chatwright`, or as a Castwright plugin.

Add `?stats=1` to either page for a readout in the corner: frames per second over the last second, the slowest frame of the last five, and how many avatars or emotes are drawn. Run `-demo 100` with that in OBS and you know whether your machine keeps up before you're live.

## Emote effects

A second page, `http://127.0.0.1:3232/emotes`, throws emotes around the whole canvas. Add it as its own browser source at your canvas size, above everything else. Five presets:

- **explode** — out from the middle, all at once
- **fountain** — up from the bottom and back down
- **rain** — down the full width
- **firework** — shells that climb, then burst
- **spell** — a word or two (up to 16 characters) written in emotes

Bigger moments get more emotes, larger ones and more time — 5 gifts clearly beat 1, and it tops out before 5000 bits bury the stream. The emotes are the ones chat has used lately; until there are any, it throws plain shapes. When a moderator deletes a message or bans someone, their emotes leave the screen and the pool too, unless someone else has used the same ones. Animated emotes play — GIF, WebP and AVIF — once their frames are decoded. Ones the browser can't decode, or that are too big to keep in memory, show their first frame.

Under Castwright, its event rules and Stream Deck keys set them off: a sub explodes, a raid rains, a key spells GG. The rules are in [docs/setup.md](docs/setup.md#emote-effects-from-castwright). Chat can too: turn on *Emotes in chat set off a small burst* on the settings page, and a message with emotes throws a handful of them, at most once every 10 seconds (you pick). It's off out of the box. The buttons at the bottom of that page fire any preset by hand, with or without Castwright. Either way the page has to be open somewhere — with nowhere to draw, whoever asked gets told so.

`?scale=1.5` makes every emote half as big again (0.25–4), `?animate=0` keeps animated ones on their first frame, for slower machines, and `?stats=1` shows the frame rate. Don't add the source and nothing loads — it's a separate page with its own socket.

## Chat commands

| Command | What it does | Cooldown |
|---|---|---|
| `!jump` | your avatar jumps | 5 s each |
| `!color <name or #hex>` | changes your name tag colour: red, orange, yellow, green, teal, blue, purple, pink, white, gray, gold, or `#rrggbb` | 10 s each |
| `!avatar <name>` | picks a different avatar; `!avatar pack/name` when two packs share a name | 10 s each |
| `!avatars` | lists the avatars in your bubble, or a few from each pack when they don't all fit | 30 s for everyone |
| `!attack @someone` | swings at another viewer's avatar, which gets knocked into a hop | 15 s each, 2 s for everyone |
| `!hug @someone` | walks over to another viewer's avatar and hugs it, hearts included | 15 s each, 2 s for everyone |
| `!dance` | dances on the spot for a few seconds | 10 s each |
| `!sit` | sits down and stays put until you use a command, or `!sit` again | 2 s each |

Your first message can be a command — it spawns your avatar and runs. Command messages don't show in bubbles. Moderators and the broadcaster skip cooldowns. Each command can be turned off, renamed or limited to subscribers, VIPs, mods or the broadcaster on the settings page. If an upgrade adds a command whose word you already gave to another one, yours keeps it and the new one starts turned off.

## Stream events

Under Castwright, stream events land on the avatars too:

- **Follows, subs, resubs, gifts, memberships, cheers, Super Chats and donations** play an effect on that viewer's avatar — confetti, sparkles, coins or hearts — and bring it on screen if they haven't chatted yet. Anonymous gifts have nobody to celebrate, so they're skipped.
- **A raid** walks the raider in from the left with up to 8 of their viewers behind them. The party has no name tags and leaves after two minutes; the raider stays like anyone who chatted.
- **Channel-point redemptions** do whatever their reward title is mapped to: `jump`, `attack`, `dance`, `sit`, or an effect by name. Nothing is mapped out of the box; the settings page is where you do it.

Effects are data, not code: each is a particle burst (how many, colours, shape, size, speed, gravity, lifetime) the server sends with the event, so new ones and changes don't need a new overlay. Standalone with Chatwright there are no stream events — Chatwright's feed carries chat only.

## Questwright heroes

[Questwright](https://github.com/castwright/questwright) is an idle RPG your viewers play while they watch. Give spritewright your world's address and stream token on the settings page, and a chatter who's playing looks like their hero — bard, cleric, fighter, ranger, rogue or wizard. Heroes whose players aren't chatting walk on too, up to 30, in whatever room chatters leave. Setup is in [docs/setup.md](docs/setup.md#questwright-heroes).

- **The hero wins over `!avatar`** while it's online. A pick made meanwhile is saved and shows up after.
- **Level-ups sparkle.** Pick another effect, or none, on the settings page.
- **A chat avatar keeps its chat name.** Spritewright never puts the hero's name on it, so linked accounts stay private.

## Saved viewers

Spritewright remembers each viewer's `!avatar` and `!color` in `spritewright.db` next to the binary (`-db` moves it), so they come back looking the same next stream. It's SQLite, through a pure-Go driver, so there's nothing to install.

```bash
./spritewright viewers export > viewers.json     # every saved viewer, as JSON
./spritewright viewers import viewers.json       # merge them into this machine's database
```

Import merges: choices in the file win, and each viewer keeps their earliest first-seen and latest last-seen.

## Where events come from

Spritewright doesn't talk to Twitch or YouTube itself. It reads chat and stream events from one of two places:

- **Castwright** — as a plugin. Managed by the engine, it gets the engine's address and token from the environment. Attached by hand, pass `-castwright http://127.0.0.1:4466 -castwright-token-file <file>`.
- **[Chatwright](https://github.com/castwright/chatwright)** (duplexchat before its 2.0) — standalone, next to OBS. It reads Chatwright's feed at `http://127.0.0.1:3131/events`; `-chatwright` points it somewhere else. The old `-duplexchat` flag still works for now and says it's deprecated.

Castwright wins when both are around: under Castwright, Chatwright is the chat client and its chat already comes through the engine, so reading both would double every message.

A viewer is `platform + user id`, never a display name. `-v` logs every event as it arrives.
## Sprite packs

Avatars come from sprite packs: a `pack.json` and a PNG sheet per character. To use your own, put its folder in `packs/` next to the binary (`-packs` moves that), restart, and tick it under *Sprite packs* on the settings page. Tick as many as you like; only the built-in `default` is on out of the box. Check it first with `./spritewright pack check <folder>`. Coming from Stream Avatars? `./spritewright pack import` [converts your sprite sheets](docs/sprite-packs.md#coming-from-stream-avatars). The format is in [docs/sprite-packs.md](docs/sprite-packs.md).
