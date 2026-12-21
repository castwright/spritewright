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
