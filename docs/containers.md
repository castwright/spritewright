# Containers

Spritewright runs fine in a container, on a home server or a cluster. If it can sit on the streaming machine instead, that's simpler: OBS draws the avatars there either way, and there's no network between chat and the screen.

The image is `ghcr.io/castwright/spritewright`, for Linux on amd64 and arm64. `latest` is the newest release; pin a version, like `:0.19.1`, for anything you stream with.

**The overlay has no login.** Anyone who can reach the port can watch it and read your settings, though not the Questwright token or panel key. Keep it on your LAN or VPN.

## Chat

Spritewright reads chat from [Chatwright](https://github.com/castwright/chatwright), which only answers its own machine by default. Set `"host": "0.0.0.0"` in Chatwright's `config.json`, then point Spritewright at it with `-chatwright`.

Running as a Castwright plugin from another machine isn't possible yet: Castwright only takes plugins on its own ([castwright#810](https://github.com/castwright/castwright/issues/810)).

## Docker

```bash
docker run -d --name spritewright --restart unless-stopped \
  -p 3232:3232 -v spritewright:/data \
  ghcr.io/castwright/spritewright:latest \
  -chatwright http://192.168.1.20:3131/events
```

Point OBS's browser source at port 3232 on that machine. To see it move before chat is wired up, use `-demo 20` in place of the `-chatwright` line.

## Kubernetes

[`packaging/kubernetes/spritewright.yaml`](https://github.com/castwright/spritewright/blob/main/packaging/kubernetes/spritewright.yaml) is a volume, a deployment and a service. Change the `-chatwright` address and pin the image, then:

```bash
kubectl create namespace spritewright
kubectl -n spritewright apply -f spritewright.yaml
```

There's no ingress in it, because everyone's is different. If you add one, it has to pass websockets through. Keep it at one replica: the database is SQLite, and two copies would run two different shows. For the same reason, give it block storage and not an NFS share.

## Settings

The settings page opens from anywhere, but saving only works from the machine Spritewright runs on. In a container that means coming in through the front door the app thinks is local:

- **Kubernetes:** `kubectl -n spritewright port-forward deploy/spritewright 3232`, then open `http://127.0.0.1:3232/settings`.
- **Docker on Linux:** run it with `--network host` in place of `-p`, and open the page on that machine.
- **Anywhere:** edit `config.json` in the volume and restart.

## What's in `/data`

| Path | What |
|---|---|
| `spritewright.db` | Viewers' saved avatars and colours |
| `config.json` | Your settings, once you've saved some |
| `packs/` | Your sprite packs, one per folder |

Everything runs as user 65532, so that's who has to be able to write there. Back it up with the app stopped, or export the viewers while it runs:

```bash
docker exec spritewright /spritewright viewers export -db /data/spritewright.db > viewers.json
```
