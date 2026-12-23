# Setting up spritewright

Spritewright is one program. It reads chat from Castwright or Chatwright, and serves the avatar overlay and its settings page on `127.0.0.1:3232`. Nothing to install alongside it — no Node, no database server.

## Get it

Download the archive for your machine from the [releases page](https://github.com/castwright/spritewright/releases) and unpack it. Each one has the `spritewright` binary, `castwright-plugin.toml`, the license, this guide and the sprite pack guide; Linux's also has a systemd unit. `SHA256SUMS` on the release lets you check the download:

```bash
sha256sum -c --ignore-missing SHA256SUMS
```

Put the folder wherever you like. Spritewright keeps its settings (`config.json`), its viewer database (`spritewright.db`) and any extra sprite packs (`packs/`) next to the binary.

## With OBS (standalone)

You need [Chatwright](https://github.com/castwright/chatwright) (duplexchat before its 2.0) running for chat — spritewright reads its feed at `http://127.0.0.1:3131/events`.

1. Run `spritewright`. It prints the overlay and settings addresses.
2. In OBS, add a **Browser** source: URL `http://127.0.0.1:3232/`, width your canvas width, height about 300. Put it along the bottom of the scene.
3. Open `http://127.0.0.1:3232/settings`, press **Chat line** under *Try it*, and watch a test viewer walk on.

For emote effects, add a second **Browser** source: URL `http://127.0.0.1:3232/emotes`, your canvas width and height, at the top of the scene. The buttons under *Try the emote effects* on the settings page set them off.

Standalone, avatars come from chat only. Follows, subs and raids need Castwright.

## With Castwright

Spritewright is a Castwright plugin. Castwright wins when both are around: under Castwright, chatwright's chat already comes through the engine, so spritewright reads the engine only.

1. Make the plugin's folder and unpack the archive into it:
   - Linux: `~/.config/castwright/plugins/spritewright/`
   - macOS: `~/Library/Application Support/castwright/plugins/spritewright/`
   - Windows: `%APPDATA%\castwright\plugins\spritewright\`
2. In the booth's plugin manager, enable **Spritewright**. It asks for three things: reading chat, reading stream events, and offering a source.
3. Add the **Chat avatars** source to a scene (it's `plugin://spritewright/overlay`).

The engine starts and stops spritewright itself. Its settings page is still `http://127.0.0.1:3232/settings`.

To attach a spritewright you run yourself instead, make it a token in the plugin manager, save the token to a file, and run:

```bash
spritewright -castwright http://127.0.0.1:4466 -castwright-token-file ~/.config/spritewright/token
```

## Linux: run it in the background

The archive's `spritewright.service` is a systemd user unit:

```bash
mkdir -p ~/.local/share/spritewright ~/.config/systemd/user
cp spritewright ~/.local/share/spritewright/
cp spritewright.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now spritewright
journalctl --user -u spritewright -f     # its log
```

`config.json`, `spritewright.db` and `packs/` then live in `~/.local/share/spritewright`.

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
| `-config` | `config.json` next to the binary | settings file |
| `-db` | `spritewright.db` next to the binary | saved viewers |
| `-packs` | `packs/` next to the binary | extra sprite packs |
| `-chatwright` | `http://127.0.0.1:3131/events` | Chatwright's feed; `-duplexchat` is the old name |
| `-castwright`, `-castwright-token-file` | | attach to Castwright by hand |
| `-v` | off | log every event |
| `-version` | | print the version and exit |

Making your own avatars: [sprite-packs.md](sprite-packs.md).
