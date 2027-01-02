# Features

What everything does. Changing any of it is [settings.md](settings.md); getting it running is [setup.md](setup.md).

## Avatars

Someone chats, their avatar walks around the bottom of the screen, and what they said shows in a bubble — up to 140 characters and 8 emotes. They leave after 10 minutes without a word. With 50 on screen, the next chatter takes the place of whoever's been there longest. Who gets one, how long they stay and how many fit are all on the settings page.

A viewer is `platform + user id`, never a display name. Moderation counts: delete a message and its bubble goes, ban or time someone out and their avatar goes, clear chat and every bubble goes.

### Saved viewers

Spritewright remembers each viewer's `!avatar`, `!hat` and `!color`, and whether they show their Questwright hero, in `spritewright.db` next to the binary (`-db` moves it), so they come back looking the same next stream. It's SQLite, through a pure-Go driver, so there's nothing to install.

```bash
./spritewright viewers export > viewers.json     # every saved viewer, as JSON
./spritewright viewers import viewers.json       # merge them into this machine's database
```

Import merges: choices in the file win, and each viewer keeps their earliest first-seen and latest last-seen. If your database isn't next to the binary, `-db` goes after the verb: `viewers export -db <file>`.

## Chat commands

The list is in the [README](../README.md#chat-commands). The rules around it:

- **Your first message can be a command.** It spawns your avatar and runs.
- **Command messages don't show in bubbles**, unless you turn that off.
- **Moderators and the broadcaster skip cooldowns.**
- **`!attack` and `!hug` find people by login or display name**, on your own platform, and only if they're on screen.
- **They sit down by themselves too,** now and then, for 8 to 20 seconds. `!sit` is for staying down.
- **`!sit` survives other people.** Get attacked or hugged and you sit back down after. Any command of your own stands you up.
- **`!avatar` with a name it doesn't know** answers with the list, like `!avatars`.
- **`!hat` on its own** names as many hats as fit in the bubble, and says how many more there are. A hat stays on when you change avatar, as long as the new one [has a head for it](sprite-packs.md#hats).
- **Each command can be turned off, renamed or limited** to subscribers, VIPs, mods or the broadcaster on the settings page.

If an upgrade adds a command whose word you already gave to another one, yours keeps it and the new one starts turned off.

## Viewer panel

A page of buttons for what the chat commands do: pick an avatar and see it first, put a hat on it, set a name tag colour, jump, dance, sit, or hug or attack someone on screen. It has the same rules as chat — your roles, cooldowns, switched-off commands and ignore list all count, and a cooldown started in one counts in the other. Someone who isn't on screen walks on when they press something. Someone you've banned since Spritewright started doesn't, until they've chatted again; [older bans](viewer-panel.md#banned-viewers) need the ignore list.

<img src="images/panel.png" width="320" alt="The panel: a duck in a wizard hat, tabs for Avatar, Hat, Colour and Moves, and a duck in each hat to pick from">

To try it, open `http://127.0.0.1:3232/panel` on the machine Spritewright runs on, and pick who to try it as. Getting it in front of viewers takes a relay on a server they can reach: [viewer-panel.md](viewer-panel.md). Viewers sign in with Twitch, or from chat on any platform: the page shows a code like `!panel 482163`, and typing it says who they are. Twitch viewers can have it on the channel page too, as [an extension](viewer-panel.md#the-twitch-extension) you register yourself.

A viewer can also delete what's saved about them, from the bottom of the panel. [viewer-panel.md](viewer-panel.md#what-it-knows-about-viewers) lists what that is.

Roles come from chat, so a subscriber who hasn't said anything since Spritewright started counts as anyone else until they do.

## Stream events

Stream events land on the avatars too:

- **Follows, subs, resubs, gifts, memberships, cheers, Super Chats and donations** play an effect on that viewer's avatar — confetti, sparkles, coins or hearts — and bring it on screen if they haven't chatted yet. Anonymous gifts have nobody to celebrate, so they're skipped.
- **A raid** walks the raider in from the left with up to 8 of their viewers behind them. The party has no name tags and leaves after two minutes; the raider stays like anyone who chatted. Set the party to 0 and the raider comes alone.
- **Channel-point redemptions** do whatever their reward title is mapped to: `jump`, `attack`, `dance`, `sit`, or an effect by name. Nothing is mapped out of the box; the settings page is where you do it. They come from Castwright, or from a Chatwright newer than 2.2.0 with its Twitch events turned on — 2.2.0 and older don't say which reward it was.

Effects are data, not code: each is a particle burst (how many, colours, shape, size, speed, gravity, lifetime) the server sends with the event, so new ones and changes don't need a new overlay. They come from Castwright, or from Chatwright 2.2 or later when you run without it. An older Chatwright sends chat only.

## Emote effects

![Smiley and mug emotes bursting out from the middle of a dark canvas](images/emotes.png)

A second page, `http://127.0.0.1:3232/emotes`, throws emotes around the whole canvas. Add it as its own browser source at your canvas size, above everything else. Five presets:

- **explode** — out from the middle, all at once
- **fountain** — up from the bottom and back down
- **rain** — down the full width
- **firework** — shells that climb, then burst
- **spell** — a word or two (up to 16 characters) written in emotes, each scaled up past its see-through margins so the letters stay solid

Bigger moments get more emotes, larger ones and more time — 5 gifts clearly beat 1, and it tops out before 5000 bits bury the stream. The emotes are the ones chat has used lately, topped up with [your channel's own](#your-channels-own-emotes) until there are enough. With neither, it throws plain shapes. When a moderator deletes a message or bans someone, their emotes leave the screen and the pool too, unless someone else has used the same ones.

Animated emotes play — GIF, WebP and AVIF — once their frames are decoded. Ones the browser can't decode, or that are too big to keep in memory, show their first frame.

### Your channel's own emotes

So the first sub of the night doesn't land in hearts and stars, spritewright gets your channel's emotes ready up front: your sub, follower and Bits emotes, plus whatever you've added on BTTV, FFZ and 7TV. Chat's own picks still go first.

The list comes from Chatwright 2.3 or later, at the address under *Where chat comes from* — with Castwright too, since Chatwright is usually running beside it. For the Twitch ones, sign Chatwright in to Twitch. That account doesn't need a subscription. Signed out, you still get BTTV, FFZ and 7TV.

New emotes turn up within about ten minutes. If you'd rather only see what chat sends, untick *Use your channel's own emotes until chat has sent enough* on the settings page.

### Where they land

On the bottom edge of the canvas. Emotes bounce, settle and pile up on each other, then fade about five seconds later — one that's holding others up waits for them. Words from **spell** fall apart onto the same heap. Firework sparks mostly burn out in the air, and a third of them make it down.

A pile stops at a quarter of the canvas and spills the rest off the bottom. A new effect that needs the room clears it. Emotes don't land on avatars: those are a separate page.

Rather have the bottom of the screen to yourself? Untick *Emotes land on the bottom edge and pile up for a few seconds* on the settings page, and they fall past it.

### What sets them off

- **Castwright's event rules and Stream Deck keys** — a sub explodes, a raid rains, a key spells GG. The rules are in [setup.md](setup.md#emote-effects-from-castwright).
- **Chat** — turn on *Emotes in chat set off a small burst* on the settings page, and a message with emotes throws a handful of them, at most once every 10 seconds (you pick). It's off out of the box.
- **You** — the buttons at the bottom of the settings page fire any preset by hand, with or without Castwright.

Either way the page has to be open somewhere — with nowhere to draw, whoever asked gets told so. Don't add the source and nothing loads: it's a separate page with its own socket.

## Questwright heroes

[Questwright](https://github.com/castwright/questwright) is an idle RPG your viewers play while they watch. Give spritewright your world's address and stream token on the settings page, and a chatter who's playing looks like their hero — bard, cleric, fighter, ranger, rogue or wizard. Heroes whose players aren't chatting walk on too, up to 30, in whatever room chatters leave. Setup is in [setup.md](setup.md#questwright-heroes).

- **Hero or avatar is the viewer's choice.** While their hero's online, the [panel](#viewer-panel) has a switch, and `!avatar hero` and `!avatar own` do the same in chat. It's remembered, and switching doesn't lose the avatar they'd picked. Until they chat or use the panel, it's the hero that walks around.
- **Picking an avatar shows it right away**, hero or not. Someone who's never picked one shows up as their hero.
- **Level-ups sparkle.** Pick another effect, or none, on the settings page.
- **A chat avatar keeps its chat name.** Spritewright never puts the hero's name on it, so linked accounts stay private.

## Where events come from

Spritewright doesn't talk to Twitch or YouTube itself. It reads chat and stream events from one of two places:

- **Castwright** — as a plugin. Managed by the engine, it gets the engine's address and token from the environment. Attached by hand, pass `-castwright http://127.0.0.1:4466 -castwright-token-file <file>`.
- **[Chatwright](https://github.com/castwright/chatwright)** (duplexchat before its 2.0) — standalone, next to OBS. It reads Chatwright's feed at `http://127.0.0.1:3131/events`; `-chatwright` points it somewhere else. The old `-duplexchat` flag still works for now and says it's deprecated.

Castwright wins when both are around: under Castwright, Chatwright is the chat client and its chat already comes through the engine, so reading both would double every message. `-v` logs every event as it arrives.

## Demo mode

```bash
./spritewright -demo 20
```

That's 20 made-up chatters (up to 300) — they talk, use the chat commands, follow, sub, cheer and raid, and the bigger moments set off effects on `/emotes`. Nothing real is involved: it doesn't read Castwright, Chatwright or Questwright, doesn't open the viewer database, and fetches nothing. Everyone fits and stays, whatever your cap and quiet time say, and it doesn't change `config.json` — though saving on the settings page still does. It won't run with `-castwright` or `-chatwright`, or as a Castwright plugin.

Add `?stats=1` to either page for a readout in the corner: frames per second over the last second, the slowest frame of the last five, and how many avatars or emotes are drawn. How to read it is in [setup.md](setup.md#check-your-machine-keeps-up).
