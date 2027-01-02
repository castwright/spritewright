<p align="center">
  <img src="assets/logos/icon.svg" alt="Spritewright" width="128">
</p>

# spritewright

[![CI](https://github.com/castwright/spritewright/actions/workflows/ci.yml/badge.svg)](https://github.com/castwright/spritewright/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/castwright/spritewright?display_name=tag&sort=semver)](https://github.com/castwright/spritewright/releases)
[![License: AGPL-3.0](https://img.shields.io/github/license/castwright/spritewright)](LICENSE)
[![Language: Go](https://img.shields.io/badge/language-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Patreon](https://img.shields.io/badge/Patreon-IamMrCupp-F96854?logo=patreon&logoColor=white)](https://www.patreon.com/IamMrCupp)
[![Ko-fi](https://img.shields.io/badge/Ko--fi-IamMrCupp-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/IamMrCupp)
[![Buy Me a Coffee](https://img.shields.io/badge/Buy%20Me%20a%20Coffee-IamMrCupp-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/IamMrCupp)

Open-source chat avatars overlay for streamers — a Linux-friendly Stream Avatars replacement for OBS and Castwright.

![A slime in a crown, a duck in a wizard hat, a toadstool with a chat bubble, a cat, a gold knight and four more, in a row with name tags](docs/images/avatars.png)

Someone chats, and a little character with their name on it turns up on your stream, talks when they talk, and does what they tell it to. It's one program — no account, no database server, nothing to install alongside it — and it runs on Linux, macOS and Windows. That's a demo above, with made-up chatters.

## Quick start

1. Download the archive for your machine from the [releases page](https://github.com/castwright/spritewright/releases) and unpack it somewhere you can write to.
2. See it move before you wire up any chat: `./spritewright -demo 20`, then open `http://127.0.0.1:3232/`. Ctrl+C stops it.
3. Run `./spritewright` for real and add `http://127.0.0.1:3232/` to OBS as a browser source, as wide as your canvas and about 300 px tall. The background is transparent.
4. Open `http://127.0.0.1:3232/settings` and press **Chat line** to send a test viewer on.

Real chat comes from [Chatwright](https://github.com/castwright/chatwright) running next to OBS, or from Castwright with spritewright as a plugin. Spritewright doesn't talk to Twitch or YouTube itself. The whole walk-through, including the plugin and the Linux systemd unit, is [docs/setup.md](docs/setup.md).

## What it does

- **Avatars** — they wander, hop, sit down for a bit, talk in bubbles, and leave after a while of quiet. Each viewer's `!avatar`, `!hat` and `!color` are saved for next stream.
- **[Chat commands](#chat-commands)** — ten of them, each one renamable, limitable to a role, or off.
- **[Stream events](docs/features.md#stream-events)** — follows, subs, cheers, raids and channel points play out on the avatars.
- **[Emote effects](docs/features.md#emote-effects)** — a second page that throws chat's emotes around the whole canvas: explode, fountain, rain, firework, spell.
- **[Built-in packs](docs/sprite-packs.md#the-built-in-packs)** — a slime, a ghost, a duck, a UFO and seventeen more to start with, then cats, dogs, monsters, a knight, and a treasure chest with teeth. Tick the ones you want.
- **[Your own art](docs/sprite-packs.md)** — a sprite pack is a `pack.json` and a PNG sheet per character. Stream Avatars sheets [can be converted](docs/sprite-packs.md#coming-from-stream-avatars).
- **[A viewer panel](docs/viewer-panel.md)** — viewers pick an avatar and press buttons on a web page instead of typing commands. It needs a small relay on a server. There's one running at [spritewright.mrcupp.com](https://spritewright.mrcupp.com).
- **[Questwright heroes](docs/features.md#questwright-heroes)** — chatters who play [Questwright](https://github.com/castwright/questwright) look like their hero, or their own avatar if they'd rather: `!avatar hero` and `!avatar own` switch.
- **[A settings page](docs/settings.md)** — changes apply the moment you save, no restart, and only this machine can make them.
- **[A demo mode](docs/features.md#demo-mode)** — up to 300 made-up chatters, and a frame-rate readout, so you know your machine keeps up before you're live.

## Chat commands

| Command | What it does | Cooldown |
|---|---|---|
| `!jump` | your avatar jumps | 5 s each |
| `!hat <name>` | puts a hat on: crown, top hat, wizard, propeller and more; `!hat off` takes it off | 10 s each |
| `!color <name or #hex>` | changes your name tag colour: red, orange, yellow, green, teal, blue, purple, pink, white, gray, gold, or `#rrggbb` | 10 s each |
| `!avatar <name>` | picks a different avatar, or a coloring of one like `!avatar slime orange`; `!avatar pack/name` when two packs share a name | 10 s each |
| `!avatars` | lists the avatars in your bubble, or a few from each pack when they don't all fit | 30 s for everyone |
| `!attack @someone` | swings at another viewer's avatar, which gets knocked into a hop | 15 s each, 2 s for everyone |
| `!hug @someone` | walks over to another viewer's avatar and hugs it, hearts included | 15 s each, 2 s for everyone |
| `!dance` | dances on the spot for a few seconds | 10 s each |
| `!sit` | sits down and stays put until you use a command, or `!sit` again | 2 s each |
| `!panel <code>` | signs you in to the [viewer panel](docs/viewer-panel.md), with the code it shows | 3 s each |

Your first message can be a command — it spawns your avatar and runs. The rest of the rules are in [docs/features.md](docs/features.md#chat-commands).

## Guides

- [Setting up](docs/setup.md) — OBS, Castwright, Questwright, systemd, macOS, Windows, upgrading, every flag
- [Containers](docs/containers.md) — Docker and Kubernetes
- [Viewer panel](docs/viewer-panel.md) — running the relay, and what it knows about your viewers
- [Features](docs/features.md) — what everything does, in detail
- [Settings](docs/settings.md) — every `config.json` key, and the browser source's URL options
- [Sprite packs](docs/sprite-packs.md) — making your own avatars
- [Troubleshooting](docs/troubleshooting.md) — nothing on screen, no chat, a pack that won't load
- [How it works](docs/how-it-works.md) — from a chat message to the screen, and what each folder is for
- [Contributing](https://github.com/castwright/spritewright/blob/main/CONTRIBUTING.md) — building, testing, commits

## Building

You need Go 1.27+ and Node 22+.

```bash
make build      # builds the overlay, then the Go binary
./spritewright  # serves the overlay at http://127.0.0.1:3232/
```

The binary embeds the overlay page, so build the overlay first. Plain `go build` works without it, but the page then says it isn't built. `make test` runs the Go and overlay tests.

AGPL-3.0. If you draw, more characters are always welcome: [sprite packs](docs/sprite-packs.md) says how.
