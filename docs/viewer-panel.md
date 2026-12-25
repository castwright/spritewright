# Viewer panel

A web page where viewers pick their avatar, set their name tag colour, and jump, dance, sit, hug and attack without typing a command. What it does, and the rules it follows, is in [features.md](features.md#viewer-panel).

Your streaming machine shouldn't be reachable from the internet, so there's a second piece: a **relay**, on a server viewers can reach. They sign in there and press buttons. Spritewright connects out to it and answers, so you don't open any ports at home.

If the relay's down, the page stops working and nothing else does. Chat commands never go near it.

Viewers sign in with Twitch. YouTube and Kick viewers don't have a way in yet.

## Run the relay

You need a server with a public `https` address. The relay is the same program as Spritewright — `spritewright relay` — and the same image. It has no database and nothing to back up.

**1. Make a Twitch app.** In the [Twitch developer console](https://dev.twitch.tv/console/apps), register an application with `https://<your address>/login/callback` as an OAuth redirect URL. Keep its client ID and make a secret. An app you already have works too: add the redirect URL to it.

**2. Write `relay.json`.** There are no secrets in it. Each `*_env` is the name of an environment variable that holds one.

```json
{
  "public_url": "https://avatars.example.com",
  "trust_forwarded": true,
  "channels": [{ "id": "yourchannel", "key_env": "CHANNEL_KEY" }],
  "twitch": { "client_id": "your-client-id", "client_secret_env": "TWITCH_CLIENT_SECRET" }
}
```

| Key | Default | |
|---|---|---|
| `public_url` | — | The address viewers open. |
| `channels` | — | Who can connect a Spritewright: an `id` for the address (`/c/<id>`) and where its key is. One relay can serve several streamers. |
| `twitch` | — | The app viewers sign in through. |
| `trust_forwarded` | `false` | Turn it on behind a proxy that adds the visitor's address to `X-Forwarded-For`, or everyone shares one sign-in limit. Leave it off with no proxy, or anyone can dodge the limit. |
| `addr` | `:8080` | Where it listens. |
| `session_key_env` | `SPRITEWRIGHT_SESSION_KEY` | Signs viewers' sign-ins. Change the key and everyone signs in again. |

**3. Make the keys.** The session key, and one for each channel. Each is at least 32 characters and different from the rest:

```bash
openssl rand -hex 32
```

**4. Start it.** On a cluster, [`packaging/kubernetes/relay.yaml`](https://github.com/castwright/spritewright/blob/main/packaging/kubernetes/relay.yaml) is the config, a deployment and a service. With Docker, put the three secrets in `relay.env`:

```bash
docker run -d --name spritewright-relay --restart unless-stopped \
  -p 127.0.0.1:8080:8080 --env-file relay.env \
  -v "$PWD/relay.json:/etc/spritewright/relay.json:ro" \
  --entrypoint /spritewright \
  ghcr.io/castwright/spritewright:latest \
  relay -config /etc/spritewright/relay.json
```

Put your `https` proxy in front of it. It has to pass websockets through, leave quiet ones open for 30 seconds or more, and see visitors' real addresses — behind a tunnel or a CDN, that usually takes a setting of its own. Run one copy: Spritewright connects to one, and the others would say the stream's off.

## Connect Spritewright

On the settings page, under **Viewer panel**, enter the panel address (`https://avatars.example.com/c/yourchannel`) and the channel key, and save. Reload the page and it says whether it's connected.

Then give viewers the address: a link panel on your channel page, or a chat bot command. Spritewright can't post it for you — it reads chat and never writes to it.

Only one Spritewright at a time can use a channel's key. A second one takes over, and the first stops until you restart it.

## Banned viewers

Ban someone while Spritewright's running and the panel won't bring them back until they've chatted again. It doesn't know about bans from before it started, and Twitch still lets a banned account sign in. For anyone you never want on screen, add their login to *Never give these chatters an avatar* on the settings page.

## What it knows about viewers

| Where | What | For how long |
|---|---|---|
| The viewer's browser | A signed cookie with their Twitch login and display name | 7 days, or until they sign out |
| | A cookie that ties a sign-in to the browser it started in | 10 minutes at most |
| The relay | Nothing on disk. In memory: request counts by login and by address, and copies of avatar pictures | Until it restarts |
| Your machine | The avatar and colour they picked, with first and last seen times, by login — the same as `!avatar` and `!color` save | Until you delete it |

Signing in asks Twitch for no permissions. The relay reads the login and display name, then drops the token without saving it.

Whoever runs the relay decides who a viewer is, so connect only to one you trust. It can press any button as any viewer, your mods included, change the avatars they've saved, and see who's on screen. It can't read chat, change your settings or reach anything else on your machine.
