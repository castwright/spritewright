# Troubleshooting

Find what you're seeing, run the check, apply the fix. Most answers are in spritewright's log: the terminal you started it in, `journalctl --user -u spritewright` for the systemd unit, or the plugin's log in Castwright's plugin manager. Lines there start with `spritewright:`; they're quoted here without it.

## Nothing on screen

**Is it running?** A good start prints these:

```
overlay at http://127.0.0.1:3232/
emote effects at http://127.0.0.1:3232/emotes
settings at http://127.0.0.1:3232/settings
reading events from chatwright
```

If it stopped with `listen tcp 127.0.0.1:3232: bind: address already in use` (worded differently on Windows), something's already on that port — usually another copy of spritewright. Stop that one, or start this one with `-addr 127.0.0.1:3233` and use that port in OBS.

**Does the page work outside OBS?** Open `http://127.0.0.1:3232/?stats=1` in a browser. It'll be blank apart from a readout in the top left corner.

- **`spritewright: overlay not built`** — the binary was built with plain `go build`. Run `make build`.
- **No readout** — the page couldn't start drawing. Your browser's console says why.
- **`0 avatars`** — the page is fine and nobody's on it. Carry on.

**Send a test.** Open `/settings` and press **follow** under *Try it*. A test viewer turns up → the overlay works, and what's missing is [chat](#no-chat). Use follow rather than **Chat line** here: with *Who gets an avatar* on `subscribers`, the test chatter isn't one and won't show. (If you've set the follow effect to none, use **raid**.)

**Works in a browser, not in OBS?** Check the browser source's URL and that it's in the scene you're looking at. Then `ground` — it's measured up from the bottom of the source, so `ground=400` in a 300 px source puts everyone above the top.

The overlay reconnects on its own after a restart, within about 10 seconds. If the restart brought an update or a changed sprite pack, the page reloads itself too. You don't have to refresh it — except once, going from 0.24.0 or older.

## No chat

The log says which source spritewright reads, `reading events from chatwright` or `reading events from castwright`, and then whether it got through.

| Log line | What to do |
|---|---|
| `chatwright: connected to …` | It's connected. See below. |
| `chatwright: connect: … connection refused; retrying in …` | Chatwright isn't running, or it's on another port. Start it, or fix *Chatwright feed* on the settings page. |
| `chatwright: connect: 404 Not Found; …` | Something's there, but not the feed. The address ends in `/events`. |
| `chatwright: feed closed; …` | Chatwright stopped, or the address isn't its feed. |
| `castwright: connected to …` | It's connected. See below. |
| `castwright: connect: …` | The engine isn't there, or didn't let it in. Check the address and the token. |
| `castwright: hello refused (409): …` | [Castwright's waiting on you](#castwright-says-somethings-pending). |
| `plugin token: open …: no such file or directory; fix it at …/settings. Reading Chatwright until then` | The token file on the settings page isn't there. |
| `plugin token file … is empty; fix it at …` | It's there, with nothing in it. |

It retries on its own: after a second, then twice as long each time, up to 30 seconds.

**Connected, still nobody?** Restart it with `-v`, which logs every event:

```
chat twitch:somebody (Somebody): 1 parts
```

- **Lines show up** — chat's arriving, and a rule is keeping people off. See [some people don't get an avatar](#some-people-dont-get-an-avatar).
- **No lines** — the source isn't sending any. Check that chat shows up in Chatwright or Castwright itself.

Chat from before spritewright connected doesn't count. Someone has to say something new.

**Chat works but follows, subs and raids don't?** Without Castwright, they need Chatwright 2.2 or later; an older one only sends chat. Follows and channel points also need Twitch events turned on in Chatwright's panel, and channel points need a Chatwright newer than 2.2.0 — older ones don't say which reward it was.

## Black or white background in OBS

The overlay and `/emotes` are transparent, so a solid background comes from somewhere else.

- **It's not a browser source.** A window or display capture of a browser brings the browser's own background. Add a **Browser** source with the URL instead.
- **Custom CSS.** If you've put a `background` in the browser source's *Custom CSS* box, take it out.
- **Wrong page.** `/settings` has a background. The overlay is `/` (or `/overlay`), the effects are `/emotes`.

In an ordinary browser tab the page looks white or black. That's the tab, not the overlay.

## Some people don't get an avatar

Check these in order. The first three are under *Avatars* on the settings page.

- **Who gets an avatar.** On `subscribers`, only subscribers, members, VIPs, mods and the broadcaster do. A follow or a sub still brings anyone on.
- **Never give these chatters an avatar.** The list matches a login, an id or a display name, in any case. It comes with the common bots on it.
- **Most on screen.** 50 out of the box. When it's full, a new chatter replaces whoever's been there longest, so in a busy chat people vanish while they're still talking. Raise it if [your machine keeps up](#its-slow).
- **They've gone quiet.** Avatars leave after 10 minutes without a word, and come back with the next message.
- **A ban or timeout.** The avatar goes at once. It's back when they next chat.
- **They're there, without a name.** Raid parties don't have name tags, and `names=0` in the URL hides everyone's.

## A sprite pack doesn't load or doesn't show up

**1. Did you restart?** Packs load at start. The log has a line for each one:

```
pack my-pack: loaded "My pack", 2 avatars
```

**2. No line at all?** The folder's in the wrong place. It's `packs/my-pack/pack.json`, with `packs/` next to the binary, or wherever `-packs` points. Folders starting with a dot are left out.

**3. Does it say `pack my-pack: skipped`?** The lines above it say why. Run the check yourself:

```bash
./spritewright pack check packs/my-pack
```

| Message | Fix |
|---|---|
| `no pack.json: …` | It's missing, or one folder too deep — unzipping often does that. |
| `pack folder "My_Pack" must be lowercase letters, digits and dashes` | Rename the folder. |
| `pack.json: json: unknown field "…"` | A typo, or a key that doesn't exist. |
| `animation "walk" is missing` | `idle` and `walk` are required. |
| `sheet "…" is 128x128; the animations need at least 192x160 …` | The sheet's too small for the rows and frames in `pack.json`. |
| `walk frame 6 (row 1, column 5) is empty` | `frames` is higher than what's drawn, or the frame size is wrong. |

Lines that start with `warning:` don't stop a pack loading.

**4. Is it ticked?** Loading a pack doesn't turn it on. Tick it under *Sprite packs* on the settings page. `— not loaded` next to a name there, or `pack my-pack: on in the settings, but viewers can't get it: it isn't loaded` in the log, means it's ticked but missing: back to step 2.

**5. Loaded and ticked, but nobody's wearing it?** People already on screen keep what they have. Try `!avatar my-pack/knight`, with one of its avatars.

**6. Old art after changing a sheet?** The open page keeps the sheets it has. Refresh the browser source.

The format, and the rest of the rules, are in [sprite-packs.md](sprite-packs.md).

## Emote effects don't fire

**Is the page open?** `/emotes` is its own browser source, separate from the avatars. Press a button under *Try the emote effects* on the settings page. With nowhere to draw, it answers:

```
no emotes page is open: add the /emotes source to a scene, or open it in a browser
```

**The buttons work, but nothing else sets it off?**

- **From chat** — it's off until you tick *Emotes in chat set off a small burst*. After that it's one burst every 10 seconds for everyone together, and chatters on the ignore list don't count.
- **From subs, raids and cheers** — that takes [event rules in Castwright](setup.md#emote-effects-from-castwright). Spritewright doesn't come with any. Standalone, subs, raids and cheers play on the avatars but don't set off emote effects. Only chat emotes and the settings page's buttons do.
- **From Castwright, and the log says `emote effects are off, avatars still work`** — [a permission is missing](#castwright-says-somethings-pending).

**Plain hearts and stars instead of emotes?** Chat hasn't used an emote since spritewright last connected and [your channel's own](features.md#your-channels-own-emotes) aren't there, or the images didn't load in time. The log says how that went: `the channel's own emotes: 42 ready`, or why not.

**`spell` refused?** `spell needs some text` means nothing drawable was left. It writes letters, numbers and `! ? . ' + - # &`.

## Castwright says something's pending

Castwright stops a plugin whose new version asks for more than you approved, avatars and all. Open the booth's plugin manager and approve the list. Spritewright asks for four things: `chat:read`, `events:read`, `sources:provide` and `actions:provide`.

If you run spritewright yourself and attach it, its log has Castwright's reason:

- **`castwright: hello refused (409): …`** — Castwright won't take the plugin as it is. The rest of the line says why: it isn't enabled, it needs approval, or the version doesn't match the manifest in the plugins folder. Fix that in the plugin manager. Spritewright keeps trying, so it connects by itself after.
- **`castwright: emote effects are off, avatars still work: hello refused (409): …`** — Castwright said no to the emote effects, so spritewright went on without them. Approve `actions:provide`, check that the manifest in the plugins folder is from the same version, then restart spritewright. It doesn't ask again while it's connected.

## Settings won't save, or don't do anything

**`Not saved:`** comes with the reason.

| Reason | Fix |
|---|---|
| `avatars.max_avatars: 500; must be 1 to 300`, and others like it | Fix that field. The limits are in [settings.md](settings.md#every-key). |
| `settings change only from this machine` | Open the page on the computer spritewright runs on. |
| `open the settings page at 127.0.0.1 or localhost` | You used another name for this machine. |
| `settings don't change through a proxy` | Go straight to `http://127.0.0.1:3232/settings`. |
| `settings change only from the settings page` | Something else sent it: another site, or a script. |
| `saving: …` | Spritewright can't write to `config.json`'s folder. Move it somewhere you own, or point `-config` at a file you can write to. |
| `plugin token: …` | The Castwright token file can't be read. |

**Saved, but the source didn't change?** Look for a note under *Where events come from*. Castwright started spritewright, a flag set the source, or a demo is running — and each of those wins over the page. [What overrides what](settings.md#what-flags-override).

**Everything's back to defaults?** The log says why:

```
settings: /path/to/config.json: json: unknown field "avatarz"; using defaults until the settings page saves new ones
```

Fix that and restart. Don't press Save first: it writes the defaults over your file. If there's no such line, spritewright is reading a different file. It uses the one next to the binary, so a new version in a new folder starts fresh until you [copy yours across](setup.md#get-it).

**Edited `config.json` and nothing happened?** It's read once, at start. Restart.

## Questwright heroes don't match

Reload the settings page and read the line under *Questwright heroes*.

| It says | What to do |
|---|---|
| nothing | It's off, or hasn't had an answer yet. Check the world address is saved, wait 10 seconds and reload. A demo doesn't read Questwright at all. |
| `Connected. Heroes online: 0.` | It works, and nobody's playing. |
| `Not working: it refused the stream token` | Paste the token again. |
| `Not working: no heroes at that address: …` | The address should end in `/w/<world id>`, and the world needs a stream token set. |
| `Not working: that address redirects; use the one it leads to` | Use the final address, `https` and all. The token isn't sent on through a redirect. |
| `Not working: that address isn't a questwright world` | Something else answered. |
| `Not working: asked too often; …` | Something else is using the same token. |
| `Not working: can't reach it: …` | Questwright's down, or the address is wrong. |

**Connected, but someone doesn't look like their hero?**

- **They have to be online in Questwright.** Chatting isn't enough.
- **Twitch matches by login, YouTube by channel.** Someone who's never chatted in Questwright's Twitch channel since the token was set won't match until they do.
- **They look like an adventurer.** They haven't picked a class yet, or it's one the hero pack has no art for.
- **They've picked an avatar.** A pick beats the hero, even one from before they started playing. `!avatar hero` or the switch in the viewer panel brings the hero back.

**Heroes who aren't chatting don't show up?** They only get the room chatters leave, and at most 30 of it. The ignore list covers them too, by hero name or chat login, and so does a ban.

## It's slow

Measure it first. Put `?stats=1` on the browser source's URL, or run [a demo](setup.md#check-your-machine-keeps-up) with as many chatters as you'd expect, and read the corner.

If the frame rate's low or the slowest frame is long, try one of these at a time:

- **Fewer frames** — in OBS, tick *Use custom frame rate* in the browser source's properties and set FPS to 20. In Castwright, set `fps = 20` on the browser source; it's 30 if you don't. Avatars walk as fast as before, in fewer steps — but stay at 10 or above, since below that they slow down. With 15 of them on a Mac, drawing 20 frames a second took about half the CPU of 60, and a quarter less than 30.
- **Fewer avatars** — lower *Most on screen*, and *Most heroes who aren't chatting* if you use Questwright.
- **Smaller raids** — lower *Raid party size*.
- **Less to draw** — `names=0` and `bubbles=0` in the overlay's URL.
- **Still emotes** — `animate=0` in the `/emotes` URL.
- **No emote page** — if you don't use the effects, remove that browser source. The avatars don't need it.

If avatars jump to new spots now and then, the page fell so far behind that spritewright cut it off and it started over from where everyone is now. Same fixes.

## The viewer panel doesn't connect

Reload the settings page and read the line under *Viewer panel*. The log has the same one.

| It says | What to do |
|---|---|
| `connected. Viewers can open …` | It works. |
| `not connected: the relay can't be reached. …` | The relay's down, or the address is wrong. |
| `not connected: the relay doesn't know this channel and key. …` | The channel at the end of the address and the key have to match the relay's. |
| `not connected: the relay answered …` | Something else answered, often the proxy in front of the relay. Check it passes websockets through. |
| `off: another Spritewright connected with the same key, …` | Stop the other copy, then restart this one. |

**Viewers see "The stream's avatars are off right now."** Spritewright isn't connected to the relay.

## Still stuck

[Open an issue](https://github.com/castwright/spritewright/issues) with your OS, the output of `./spritewright -version`, and the log from start to problem. Read the log over first — with `-v` it has your viewers' names in it. Leave `config.json` out of it: it can hold your Questwright token and your viewer panel key, both in plain text.
