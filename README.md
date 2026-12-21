# spritewright

[![CI](https://github.com/castwright/spritewright/actions/workflows/ci.yml/badge.svg)](https://github.com/castwright/spritewright/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/castwright/spritewright?display_name=tag&sort=semver)](https://github.com/castwright/spritewright/releases)
[![License: AGPL-3.0](https://img.shields.io/github/license/castwright/spritewright)](LICENSE)
[![Language: Go](https://img.shields.io/badge/language-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Patreon](https://img.shields.io/badge/Patreon-IamMrCupp-F96854?logo=patreon&logoColor=white)](https://www.patreon.com/IamMrCupp)
[![Ko-fi](https://img.shields.io/badge/Ko--fi-IamMrCupp-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/IamMrCupp)
[![Buy Me a Coffee](https://img.shields.io/badge/Buy%20Me%20a%20Coffee-IamMrCupp-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/IamMrCupp)

Open-source chat avatars overlay for streamers — a Linux-friendly Stream Avatars replacement for OBS and Castwright

## Building

You need Go 1.27+ and Node 22+.

```bash
make build      # builds the overlay, then the Go binary
./spritewright  # serves the overlay at http://127.0.0.1:3232/
```

The binary embeds the overlay page, so build the overlay first. Plain `go build` works without it, but the page then says it isn't built.

`make test` runs the Go and overlay tests.

Add `http://127.0.0.1:3232/` to OBS as a browser source. The background is transparent. It's loopback-only by default; `-addr` changes that.

## Where events come from

Spritewright doesn't talk to Twitch or YouTube itself. It reads chat and stream events from one of two places:

- **Castwright** — as a plugin. Managed by the engine, it gets the engine's address and token from the environment. Attached by hand, pass `-castwright http://127.0.0.1:4466 -castwright-token-file <file>`.
- **duplexchat** — standalone, next to OBS. It reads duplexchat's feed at `http://127.0.0.1:3131/events`; `-duplexchat` points it somewhere else.

Castwright wins when both are around: under Castwright, duplexchat is the chat client and its chat already comes through the engine, so reading both would double every message.

A viewer is `platform + user id`, never a display name. `-v` logs every event as it arrives.
## Sprite packs

Avatars come from sprite packs: a `pack.json` and a PNG sheet per character. One ships built in; drop more into a `packs/` folder next to the binary (`-packs` moves it) and check them with `spritewright pack check <folder>`. The format is in [docs/sprite-packs.md](docs/sprite-packs.md).
