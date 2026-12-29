# Setting up spritewright

Spritewright is one program. It reads chat from Castwright or Chatwright, and serves the avatar overlay and its settings page on `127.0.0.1:3232`. Nothing to install alongside it — no Node, no database server.

## Get it

Download the archive for your machine from the [releases page](https://github.com/castwright/spritewright/releases) and unpack it. Each one has the `spritewright` binary, `castwright-plugin.toml` and its `schemas/`, the licenses, the README and these guides; Linux's also has a systemd unit. `SHA256SUMS` on the release lets you check the download. On Linux, in the folder you saved both to:

```bash
sha256sum -c --ignore-missing SHA256SUMS
```

Put the folder anywhere you can write to. Spritewright keeps its settings (`config.json`), its viewer database (`spritewright.db`) and any extra sprite packs (`packs/`) next to the binary, so somewhere like `/opt` that only root can write to won't save them.

**Upgrading:** a new version unpacks to a new folder. Stop spritewright, then copy `config.json`, `spritewright.db` and `packs/` across from the old one, or it starts from scratch.

## With OBS (standalone)

You need [Chatwright](https://github.com/castwright/chatwright) (duplexchat before its 2.0) running for chat — spritewright reads its feed at `http://127.0.0.1:3131/events`.

1. Open a terminal in the unpacked folder and run `./spritewright` (`.\spritewright.exe` on Windows). It prints the overlay and settings addresses.
2. In OBS, add a **Browser** source: URL `http://127.0.0.1:3232/`, width your canvas width, height about 300. Put it along the bottom of the scene.
3. Open `http://127.0.0.1:3232/settings`, press **Chat line** under *Try it*, and watch a test viewer walk on.

For emote effects, add a second **Browser** source: URL `http://127.0.0.1:3232/emotes`, your canvas width and height, at the top of the scene. The buttons under *Try the emote effects* on the settings page set them off.

Subs, gifts, cheers and raids work standalone too, with Chatwright 2.2 or later. Follows and channel points need Chatwright's [Twitch events](https://github.com/castwright/chatwright/blob/main/docs/TWITCH-EVENTS.md) turned on, and channel points need a Chatwright newer than 2.2.0.

## With Castwright

Spritewright is a Castwright plugin. Castwright wins when both are around: under Castwright, chatwright's chat already comes through the engine, so spritewright reads the engine only.

1. Make the plugin's folder, unpack the archive, and move what's inside its `spritewright_…` folder there, so `castwright-plugin.toml` sits directly in it:
   - Linux: `~/.config/castwright/plugins/spritewright/`
   - macOS: `~/Library/Application Support/castwright/plugins/spritewright/`
   - Windows: `%APPDATA%\castwright\plugins\spritewright\`
2. In the booth's plugin manager, enable **Spritewright**. It asks for four things: reading chat, reading stream events, offering sources, and offering actions (the emote effects).
3. Add the **Chat avatars** source to a scene (it's `plugin://spritewright/overlay`).
4. For emote effects, add **Emote effects** on top of everything, at your canvas size, and give them something to react to — see below.

The engine starts and stops spritewright itself. Its settings page is still `http://127.0.0.1:3232/settings`.

To attach a spritewright you run yourself instead, make it a token in the plugin manager, save the token to a file, and run:

```bash
spritewright -castwright http://127.0.0.1:4466 -castwright-token-file ~/.config/spritewright/token
```

### Upgrading from 0.6 or older

Emote effects need a permission older versions didn't ask for. After the new files are in place, Castwright stops the whole plugin — avatars too — until you approve the new list in the plugin manager. It's one click, but do the upgrade off air.

### Emote effects from Castwright

Spritewright offers five actions, one per [effect](features.md#emote-effects). Fire them from an event rule (booth → Plugins → **Event rules**, or the engine config) or a Stream Deck **Plugin action** key:

| Action | Takes |
|---|---|
| `emotes.explode`, `emotes.fountain`, `emotes.firework` | `count`, `tier` |
| `emotes.rain` | `count`, `tier`, `channel`, `login` |
| `emotes.spell` | `text` (required), `count`, `tier` |

- **`count`** is how big the moment was — subs, bits, raiders. More gets you more and bigger emotes, and most effects last longer. Leave it out and it's 1.
- **`tier`** is a sub's tier. Tier 2 counts double, Tier 3 five times.
- **`text`** is cut to 16 characters. Letters, numbers and `! ? . ' + - # &` get drawn, underscores become spaces, the rest is left out. If nothing's left, the effect is refused — a display name in Japanese, say, so use `{user_login}` for names.
- **`channel`** and **`login`** are the raider's. The rain is then in the raiding channel's BTTV, FFZ and 7TV emotes. If it has none, it's emotes the raider has sent in your chat, and failing that, anyone's and your own.

To find a raiding channel's emotes, spritewright asks BTTV, FFZ and 7TV about its Twitch id — only when a rule passes `channel`, and nothing else about your stream goes with it. It leaves out 7TV emotes marked as adult or flashing, but nobody has vetted the rest: they're whatever that channel added. Keep `min` on the rule, or drop `channel` and `login` from it to rain your own chat's emotes instead. A raider's Twitch emotes aren't included; Twitch only hands those out with a login.

Rules to start from:

```toml
[[alerts.actions]]
id = "sub-explosion"
kind = "sub"
plugin = "spritewright"
action = "emotes.explode"
params = { count = "{count}", tier = "{tier}" }

[[alerts.actions]]
id = "raid-rain"
kind = "raid"
platform = "twitch"
min = 5
plugin = "spritewright"
action = "emotes.rain"
params = { channel = "{user_id}", login = "{user_login}", count = "{viewers}" }

[[alerts.actions]]
id = "big-cheer"
kind = "cheer"
min = 1000
plugin = "spritewright"
action = "emotes.spell"
params = { text = "{user_login}", count = "{bits}" }
```

Event rules need Castwright engine 0.1.99 or later. The avatars play their own effects on the same events; turn those off per event on spritewright's settings page if both is too much.

If nothing shows, check that the **Emote effects** source is in a live scene. The rule or key that asked is told `no emotes page is open` when it isn't.

## Check your machine keeps up

Run a demo in place of the real thing, with as many made-up chatters as you'd ever expect:

```bash
./spritewright -demo 100
```

Then put `?stats=1` on the end of the browser source's URL — `http://127.0.0.1:3232/?stats=1`, or `/emotes?stats=1` — and read the corner. You want the frame rate at whatever the browser source is set to — your OBS frame rate unless you've ticked *Use custom frame rate*, and 30 in Castwright unless it has its own `fps` — and the slowest frame not much longer than the rest (16.7 ms at 60 fps, 33.3 at 30). Not keeping up? [Run it slower](troubleshooting.md#its-slow). Raids bring a few extra avatars for two minutes, so the count goes past 100 now and then.

A demo reads no chat and leaves your saved viewers and settings alone. Stop the copy you normally run first, since both want port 3232. Take `?stats=1` off before you go live.

## Questwright heroes

Chatters who play [Questwright](https://github.com/castwright/questwright) can look like their hero. It works the same with OBS or Castwright.

1. Give your Questwright world a stream token. Its docs say how: [Heroes for a stream overlay](https://github.com/castwright/questwright/blob/main/docs/live-api.md#heroes-for-a-stream-overlay).
2. On spritewright's settings page, under *Questwright heroes*, enter the world's address, like `http://localhost:8080/w/default`, and that token. Save.
3. Reload the page. It says **Connected** and how many heroes are online, or what's wrong.

- **Who's who:** Twitch chatters match by login, YouTube ones by channel. Someone who's never chatted in Questwright's Twitch channel since the token was set won't match until they do.
- **Too crowded?** *Most heroes who aren't chatting* caps the extras. `0` leaves only chatters.
- **Bots, and people you've banned:** the ignore list covers heroes, by hero name or chat login. Ban or time someone out and their hero goes too, until they chat again.
- **Levels are off by default.** Questwright's leaderboard is public, so a level next to a chat name can give away which hero is theirs.
- **The token is a password.** It shows which of your viewers' accounts belong together. Spritewright keeps it in `config.json` and never shows it again, so don't share that file. If Questwright runs on another machine, use an `https` address.
- **Questwright goes down:** heroes stay for a minute, then everyone's own avatar comes back.

## Linux: run it in the background

The archive's `spritewright.service` is a systemd user unit. Stop any copy you started by hand, then, from the unpacked folder:

```bash
mkdir -p ~/.local/share/spritewright ~/.config/systemd/user
cp spritewright ~/.local/share/spritewright/
cp spritewright.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now spritewright
journalctl --user -u spritewright -f     # its log
```

`config.json`, `spritewright.db` and `packs/` then live in `~/.local/share/spritewright`. If you've already set spritewright up somewhere else, copy yours there before the `enable` line.

To upgrade, stop it first — Linux won't copy over a program that's running:

```bash
systemctl --user stop spritewright
cp spritewright ~/.local/share/spritewright/
systemctl --user start spritewright
```

## macOS

The binary is universal (Intel and Apple silicon) and not signed yet, so macOS stops it the first time. Either right-click it in Finder and choose **Open**, or clear the quarantine flag once:

```bash
xattr -d com.apple.quarantine spritewright
```

## Windows

Run `spritewright.exe`. Windows may warn that it's from an unknown publisher; **More info → Run anyway**. Allow it on private networks if the firewall asks — it only listens on `127.0.0.1`.

## Options

| Flag | Default | |
|---|---|---|
| `-addr` | `127.0.0.1:3232` | where to serve the overlay and settings |
| `-public-url` | the address it listens on | what other machines call it, like `https://avatars.example.com`, when it's behind a proxy or in a container. Scheme and host only, no path. Castwright only takes plugins on its own machine for now |
| `-config` | `config.json` next to the binary | settings file |
| `-db` | `spritewright.db` next to the binary | saved viewers |
| `-packs` | `packs/` next to the binary | extra sprite packs; the settings page turns them on |
| `-chatwright` | `http://127.0.0.1:3131/events` | Chatwright's feed; `-duplexchat` is the old name |
| `-castwright`, `-castwright-token-file` | | attach to Castwright by hand |
| `-demo` | off | run with this many made-up chatters, 1–300, instead of real chat |
| `-v` | off | log every event |
| `-version` | | print the version and exit |

There are four subcommands too, each with its own flags:

| Command | |
|---|---|
| `spritewright pack check`, `pack import` | [check a sprite pack, or make one from Stream Avatars sheets](sprite-packs.md) |
| `spritewright viewers export`, `viewers import` | [move saved viewers](features.md#saved-viewers); `-db` picks the database |
| `spritewright relay` | [the viewer panel's public half](viewer-panel.md); `-config` is its file, `relay.json` by default |
| `spritewright extension` | [the Twitch extension's zip](viewer-panel.md#the-twitch-extension); `-relay` is required, `-out` is `spritewright-extension.zip` by default |

Those flags against `config.json`, and every key in it: [settings.md](settings.md). Something's off: [troubleshooting.md](troubleshooting.md). Making your own avatars: [sprite-packs.md](sprite-packs.md).
