# How it works

Spritewright is one Go program with its web pages inside it: the avatars, the emote effects, the settings and the viewer panel, which also comes as a Twitch extension. The program decides everything: who's on screen, where they're walking, what they're saying. The pages draw it.

## One chat message, start to finish

```mermaid
flowchart LR
    A[Castwright or Chatwright] --> B[Source]
    B --> C[Bus]
    C --> D[Avatar engine]
    D --> E[Socket /ws]
    E --> F[Overlay page]
    B --> G[Emote effects]
    G --> H[Socket /ws/emotes]
    H --> I[Emotes page]
```

1. **A source reads it.** Either the Castwright engine, over a websocket, or Chatwright's feed. Both turn what they get into the same event, so nothing after this step knows which one it was.
2. **It fans out.** The viewer's last-seen time goes in the database. The emote effects take note of any emotes in it. Then it goes on the bus, which hands it to the avatar engine. If a reader's queue is full the message is dropped for that reader — a slow part never holds up chat.
3. **Commands get the first look.** If it's `!jump`, the text is taken out of the bubble and the jump is lined up for after the avatar exists. That's why a first message can be a command.
4. **The avatar engine decides.** Is this person allowed an avatar? Do they have one? Does someone have to leave to make room? Then what goes in the bubble. Separately, four times a second, it moves everyone along: who wanders off, who lands, who's been quiet too long.
5. **What it decided goes out as small JSON commands** — spawn, move, say, leave — to every open overlay page.
6. **The page draws it.** "Walk to 840 at 60 pixels a second" is one command; the page fills in the frames.

A moderator's delete, ban or clear takes the same path, so it takes effect just as fast. Stream events do too.

## Two sockets

`/ws` is for the avatars and `/ws/emotes` is for the emote effects. They're separate so a stream that doesn't use the effects never loads any of it, and a flood of emotes never queues up behind — or in front of — the avatars.

Every connection to `/ws` starts with a snapshot of who's on screen and where. So a page that was refreshed, dropped or restarted is right again as soon as it's back. A page that falls 256 commands behind is disconnected on purpose — it reconnects and gets a snapshot, which beats drawing a backlog.

The snapshot also carries a hash of the pages and packs. When it isn't the one the page started with, what's open is out of date, so it reloads itself. A plain restart leaves the hash alone.

The avatar and emote pages never send anything back. They only listen. The settings page and the viewer panel do send requests, over plain HTTP.

## Why the logic's in Go

**Reliability beats cleverness in a browser source.** OBS can refresh the page, hide it, or run two of them. If the page decided anything, two of them would disagree and a refresh would lose everyone. With the server owning all of it, any number of pages show the same thing.

It's also easier to test. The avatar engine takes an event and a time and returns commands, so its tests have no browser, no network and no waiting.

The one thing the page works out itself is what doesn't matter: animation frames, tweening a walk, particles.

## What each folder is for

| Folder | What's in it |
|---|---|
| the top one | `main.go` wires everything together. Next to it: flags, picking the source, the demo, the `pack`, `viewers`, `relay` and `extension` commands. |
| `internal/source` | Reading Castwright and Chatwright, the demo's made-up chat, and the event they all turn into. |
| `internal/bus` | Handing each event to whoever's listening. |
| `internal/avatars` | The avatar engine: spawning, wandering, bubbles, moves, stream events, heroes. |
| `internal/commands` | Reading `!commands`, roles and cooldowns. |
| `internal/emotes` | The emote effects: which emotes, how many, how big, for how long. |
| `internal/pack` | Reading, checking and serving sprite packs, the built-in ones, and the Stream Avatars import. |
| `internal/questwright` | Asking a Questwright world who's online. |
| `internal/panel` | What a viewer can do from the panel, and the link to a relay. |
| `internal/relay` | `spritewright relay`: the panel's public half, with the sign-in, for the web page and the Twitch extension. |
| `internal/settings` | `config.json`, its limits, and the settings page's API. |
| `internal/store` | The viewer database. |
| `internal/server` | Serving the pages and the sockets. |
| `internal/wire` | The commands the pages understand. `overlay/src/wire.ts` is the same list in TypeScript; they change together. |
| `overlay` | The pages, in TypeScript; the avatars and emotes are drawn with PixiJS. The build goes into the binary. |
| `castwright` | The plugin manifest and its action schemas. |
| `schemas` | A JSON Schema for `pack.json`, for editors. |
| `packaging`, `scripts` | The systemd unit, release archives, and CI's helpers. |

## Security

Spritewright runs next to your stream and your chat, so it's built to be boring to attack.

- **Loopback only.** It listens on `127.0.0.1`, so other computers can't reach it. `-addr` can change that, and then anyone who can reach the port can open the pages and read the settings, minus the Questwright token. They still can't change anything.
- **Settings change from the settings page and nowhere else.** A change has to come from this machine, by a loopback name, from a page spritewright served, with a header a form on another site can't send. Anything that's been through a proxy is refused. So a web page you happen to have open can't touch your settings.
- **The sockets are same-origin.** Another site can't listen in on them.
- **The Questwright token never comes back out.** The page is told there is one, not what it is. It's only sent to the address you typed: redirects aren't followed, and if you change the address you have to enter the token again.
- **Viewers never reach this machine.** The [viewer panel](viewer-panel.md) goes through a relay that spritewright connects out to. All the relay can ask for is one viewer's panel, one button press, a picture from a pack that's on, or a sign-in code and who typed it. Its key gets the same treatment as the Questwright token.
- **The Castwright token is a file, not a setting.** `config.json` holds the path. The token isn't logged.
- **A sprite pack folder doesn't leak.** Only `pack.json` and the sheets it names are served.
- **It asks Castwright for what it uses** — reading chat and stream events, offering its two sources and its actions. It can't post to chat or control your stream.

What it fetches from the internet: emote images, which the pages load from wherever chat's emotes live, and BTTV, FFZ and 7TV, which it asks for your channel's emotes by its Twitch id (untick the setting and it doesn't), and for a raider's when an event rule says to. The program on your streaming machine never talks to Twitch: your sub emotes come by way of Chatwright. If you've set up the viewer panel, it also connects out to your relay, and the relay asks Twitch who viewers are. Questwright, if you've set it up, is wherever you said it is.

Want to change something? [CONTRIBUTING.md](https://github.com/castwright/spritewright/blob/main/CONTRIBUTING.md).
