# spritewright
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
