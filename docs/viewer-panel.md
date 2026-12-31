# Viewer panel

A web page where viewers pick their avatar, set their name tag colour, and jump, dance, sit, hug and attack without typing a command. What it does, and the rules it follows, is in [features.md](features.md#viewer-panel).

Your streaming machine shouldn't be reachable from the internet, so there's a second piece: a **relay**, on a server viewers can reach. They sign in there and press buttons. Spritewright connects out to it and answers, so you don't open any ports at home.

If the relay's down, the page stops working and nothing else does. Chat commands never go near it.

Twitch viewers can also have it [on the channel page itself](#the-twitch-extension), as an extension. On the web page there are two ways to sign in:

- **With Twitch**, by button.
- **From chat**, on any platform your chat comes from — so YouTube viewers can use it too. The page shows a code like `!panel 482163`, they type it in your chat, and the page signs them in. Kick will work the same way once Castwright or Chatwright can read its chat.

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
| `channels[].list_as` | — | What to call that channel on [the front page](#the-front-page), like `"Your Channel"`. Leave it out and the page doesn't mention them. |
| `twitch` | — | The app viewers sign in through. |
| `twitch.extension_secret_env`, `channels[].twitch_id` | — | Only for [the Twitch extension](#the-twitch-extension). |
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

## The front page

Open the relay's address on its own — `https://avatars.example.com` — and you get a page that says what the panel is, how to sign in, and a box to type a channel's name in. It's an address short enough to say out loud.

Give a channel a `list_as` in `relay.json` and it gets a button there too:

```json
"channels": [{ "id": "yourchannel", "key_env": "CHANNEL_KEY", "list_as": "Your Channel" }]
```

Without it, the page lists nobody. Someone who types a name still finds out whether it has a panel here. Relays newer than 0.20.0 have the page; an older one won't start with `list_as` in its config.

The characters on it are the [built-in ones](sprite-packs.md#the-built-in-packs), all free to use. Your own packs never show up there.

## Connect Spritewright

On the settings page, under **Viewer panel**, enter the panel address (`https://avatars.example.com/c/yourchannel`) and the channel key, and save. Reload the page and it says whether it's connected.

Then give viewers the address: a link panel on your channel page, or a chat bot command. Spritewright can't post it for you — it reads chat and never writes to it.

Only one Spritewright at a time can use a channel's key. A second one takes over, and the first stops until you restart it.

## Signing in from chat

It's on out of the box. Nothing to register, nothing to set up.

- **A code works once and lasts five minutes.** Chat can see it, but only the page that showed it gets signed in. The first person to type it is who the page signs in as, so the page says who that was. If a joker got there first, sign out and get a new one.
- **It's a chat command**, so you can rename it, limit it to subscribers or turn it off under *Chat commands* on the settings page. If your chat bot already answers `!panel`, rename one of them; `!panel` without a number after it is left alone here.
- **Typing someone else's code signs their page in as you.** They could change or delete your avatar and press its buttons until they sign out, a week at most. Tell chat to type only a code from their own screen.
- **It's good for your panel only.** On a relay with several streamers, a Twitch sign-in works for all of them, and a chat one is per streamer.
- **Restart Spritewright and waiting codes are forgotten.** People already signed in stay that way.

Both ends need Spritewright 0.18 or later. With an older one on the streaming machine, the page says so.

## The Twitch extension

The same panel, right on your Twitch channel: below the video, on the video, or in the mobile app. Viewers there don't leave Twitch or sign in. They press **Share my Twitch name** once, Twitch asks them to confirm, and the buttons are theirs.

You register the extension yourself, so it talks to your relay and nobody else's. It works on your own channel without Twitch reviewing it. Only offering it to other streamers needs the review.

The relay has to be 0.19 or later. An older one won't start with the extension's lines in `relay.json`.

It's been run on Twitch as a panel, by a channel's owner. On the video, in the mobile app and with other viewers it's only been tested against a stand-in, so if something's off there, [open an issue](https://github.com/castwright/spritewright/issues).

**1. Make the zip**, with your relay's address in it:

```bash
spritewright extension -relay https://avatars.example.com
```

**2. Create the extension** in the [Twitch developer console](https://dev.twitch.tv/console/extensions), and in its version settings:

| Where | What |
|---|---|
| Type of extension | Panel, Mobile and Video – Component, or the ones you want |
| Viewer path, for each | `extension.html` |
| Config path | `config.html`, which is what's there already |
| Panel height | `500` |
| Video component size | Target height `80`, aspect ratio `3` : `5`, autoscale on, scale pixels `340`. Twitch's own numbers make a wide box with tiny text. |
| Request Identity Link | Yes. Without it nobody can press anything. |
| Allowlist for URL Fetching Domains | Your relay's address, like `https://avatars.example.com` |
| Privacy policy | Twitch wants an address for one, because the panel asks who viewers are. [What it knows about viewers](#what-it-knows-about-viewers) says what to put there. |
| Files | Upload the zip |

**3. Tell the relay.** The extension has a secret of its own, separate from the app's: it's under **Extension Settings**, as the extension secret, not the Twitch API client secret. Put it in an environment variable, as Twitch shows it, and add two lines to `relay.json`:

```json
{
  "channels": [{ "id": "yourchannel", "key_env": "CHANNEL_KEY", "twitch_id": "12345678" }],
  "twitch": {
    "client_id": "your-client-id",
    "client_secret_env": "TWITCH_CLIENT_SECRET",
    "extension_secret_env": "TWITCH_EXTENSION_SECRET"
  }
}
```

`twitch_id` is your account's number, not its name. If you don't know it, put `"0"` for now: the relay logs the right one the first time you open the extension on your channel.

**4. Try it.** Move the version to **Hosted Test**, install it on your channel and activate it. Only you and the accounts you list as testers see it. "Add as a new panel" leaves the panels you already have alone.

Twitch tells the relay who you are on your own channel, so you won't see **Share my Twitch name**. Everyone else does.

With the relay down, the extension says it can't load, and chat commands carry on.

## Banned viewers

Ban someone while Spritewright's running and the panel won't bring them back until they've chatted again. It doesn't know about bans from before it started, and Twitch still lets a banned account sign in. For anyone you never want on screen, add their login to *Never give these chatters an avatar* on the settings page.

## What it knows about viewers

| Where | What | For how long |
|---|---|---|
| The viewer's browser | A signed cookie with their platform, login or user id, and display name | 7 days, or until they sign out |
| | A cookie that ties a sign-in to the browser it started in | 10 minutes at most |
| Your chat | The code someone typed, as an ordinary message | As long as the platform keeps chat |
| The relay | Nothing on disk. In memory: request counts by login, user id and address, and copies of avatar pictures | Until it restarts |
| | For the Twitch extension: which login and display name go with a Twitch user id | Until it restarts, and checked again after an hour |
| Your machine | In memory: codes waiting to be typed, and who typed them | 5 minutes |
| | The avatar, hat and colour they picked, and whether they show their Questwright hero, with first and last seen times, by login — the same as `!avatar`, `!hat` and `!color` save | Until they delete it, or you do |

**Viewers can delete theirs.** At the bottom of the panel, *Delete what's saved about me* wipes the avatar, the hat, the colour and the times off your machine and takes them off the screen. The database file is wiped too, not just marked as empty (0.25 and later; it also cleans up after older versions the first time it starts). Copies you've made yourself, like a backup or a `viewers export`, are yours to delete. It works for banned and ignored viewers too. If they chat again, Spritewright starts a new record. Both ends need a Spritewright newer than 0.19.2, or the button isn't there.

Signing in asks Twitch for no permissions. The relay reads the login and display name, then drops the token without saving it.

In the Twitch extension, the relay learns nothing about a viewer until they share their name. They can take it back in Twitch's own menu on the extension, and the panel stops working for them there. An avatar they've already picked stays, the same as one picked in chat.

Signing in from chat gives the relay the id and display name that chat has for them.

Whoever runs the relay decides who a viewer is, so connect only to one you trust. It can press any button as any viewer, your mods included, change the avatars they've saved, and see who's on screen. It can't read chat, change your settings or reach anything else on your machine.
