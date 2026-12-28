# Settings

![The settings page, with the event source and avatar sections showing](images/settings.png)

Open `http://127.0.0.1:3232/settings`. Everything there applies the moment you save — no restart. The buttons at the bottom send a fake chat line, follow, sub, cheer, raid or redemption so you can see it on the overlay before you go live.

It all lives in `config.json`, next to the binary (`-config` moves it). The page is the easy way to change it; this is what's in the file, if you'd rather edit that.

- **Leave out what you don't care about.** A missing key takes its default, so an old file picks up new settings on its own. No file at all is all defaults.
- **Commands are all or nothing.** Mention one under `commands.commands` and it needs all five of its keys.
- **Typos are errors.** One unknown key or out-of-range number and spritewright runs on defaults, saying which one in its log. Your file isn't touched — until you press Save, which overwrites it.
- **Restart after editing by hand.** Spritewright reads the file once, at start. Saving from the page before then overwrites your edit.

## Every key

### Source

| Key | Default | Range | |
|---|---|---|---|
| `source.castwright` | `""` | an `http` or `https` URL | The Castwright engine to attach to, like `http://127.0.0.1:4466`. Wins over Chatwright. Leave it empty when Castwright starts spritewright itself. |
| `source.castwright_token_file` | `""` | a file | Where the plugin token is saved. Needed with `source.castwright`. A leading `~/` is your home folder. |
| `source.chatwright` | `"http://127.0.0.1:3131/events"` | an `http` or `https` URL | Chatwright's feed. A file that still says `duplexchat` loads fine. |

One of the two addresses has to be set.

### Avatars

| Key | Default | Range | |
|---|---|---|---|
| `avatars.spawn` | `"everyone"` | `everyone` or `subscribers` | Whose chat brings an avatar on. `subscribers` also lets in members, VIPs, mods and the broadcaster. Stream events bring anyone on either way. |
| `avatars.packs` | `["default"]` | pack ids | The sprite packs viewers get avatars from. One that isn't loaded is skipped; with none left it's `default`. `questwright` can't be on this list. |
| `avatars.idle_minutes` | `10` | 1–240 | An avatar leaves after this long without a word from its viewer. |
| `avatars.max_avatars` | `50` | 1–300 | The most on screen. When it's full, heroes who aren't chatting go first, then whoever's been there longest. |
| `avatars.ignore` | `["nightbot", "streamelements", "streamlabs", "moobot", "fossabot", "wizebot", "sery_bot", "soundalerts", "kofistreambot", "commanderroot", "botrixoficial"]` | logins, ids or names | Chatters whose messages never bring an avatar on — bots, mostly. Any case. Your list replaces this one, so keep the bots you still want out. |
| `avatars.walk_speed` | `60` | 5–600 | Pixels per second on a 1920-wide canvas, give or take 20% so they don't march in step. A pack can make one of its avatars [faster or slower](sprite-packs.md#packjson). |
| `avatars.bubble_seconds` | `5` | 1–60 | How long a short message stays up. Longer ones get more, up to three times this. |
| `avatars.raid_party` | `8` | 0–50 | The most who walk in behind a raider. `0` is just the raider. |
| `avatars.raid_minutes` | `2` | 1–60 | How long the raid party stays. |
| `avatars.event_effects` | [below](#event-effects) | | The effect each stream event plays. |
| `avatars.redemptions` | `{}` | reward title → action | What a channel-point reward does: `jump`, `attack`, `dance`, `sit`, or an effect. Titles match in any case. |

### Event effects

The effects are `sparkle`, `confetti`, `hearts` and `coins`; `""` is none. Events you leave out keep their default.

| Event | Default |
|---|---|
| `follow` | `sparkle` |
| `sub` | `confetti` |
| `resub` | `confetti` |
| `gift` | `confetti` |
| `member` | `confetti` |
| `member_milestone` | `confetti` |
| `member_gift` | `confetti` |
| `cheer` | `sparkle` |
| `super_chat` | `coins` |
| `super_sticker` | `coins` |
| `donation` | `coins` |
| `charity` | `hearts` |
| `hero_level_up` | `sparkle` |

`hero_level_up` comes from Questwright; the rest come from Castwright, or Chatwright 2.2 or later. Raids and redemptions aren't here because they have settings of their own.

### Commands

| Key | Default | Range | |
|---|---|---|---|
| `commands.prefix` | `"!"` | 1–3 characters, no spaces | What a command starts with. |
| `commands.hide` | `true` | `true` or `false` | Keep command messages out of bubbles. |
| `commands.commands` | [below](#command-defaults) | | One entry per command. |
| `commands.commands.<id>.word` | [below](#command-defaults) | one word | What's typed after the prefix. Two commands that are on can't share one. |
| `commands.commands.<id>.enabled` | [below](#command-defaults) | `true` or `false` | On or off. |
| `commands.commands.<id>.level` | [below](#command-defaults) | `everyone`, `subscriber`, `vip`, `moderator` or `broadcaster` | The lowest role that can use it. `subscriber` includes YouTube members. |
| `commands.commands.<id>.user_cooldown` | [below](#command-defaults) | 0–3600 | Seconds before the same viewer can use it again. |
| `commands.commands.<id>.global_cooldown` | [below](#command-defaults) | 0–3600 | Seconds before anyone can. |

Moderators and the broadcaster skip cooldowns.

### Command defaults

| id | `word` | `enabled` | `level` | `user_cooldown` | `global_cooldown` |
|---|---|---|---|---|---|
| `attack` | `attack` | `true` | `everyone` | `15` | `2` |
| `avatar` | `avatar` | `true` | `everyone` | `10` | `0` |
| `avatars` | `avatars` | `true` | `everyone` | `0` | `30` |
| `color` | `color` | `true` | `everyone` | `10` | `0` |
| `dance` | `dance` | `true` | `everyone` | `10` | `0` |
| `hug` | `hug` | `true` | `everyone` | `15` | `2` |
| `jump` | `jump` | `true` | `everyone` | `5` | `0` |
| `panel` | `panel` | `true` | `everyone` | `3` | `0` |
| `sit` | `sit` | `true` | `everyone` | `2` | `0` |

The id never changes; the word is yours. So `!jump` as `!hop`, for subscribers, is:

```json
{
  "commands": {
    "commands": {
      "jump": { "word": "hop", "enabled": true, "level": "subscriber", "user_cooldown": 5, "global_cooldown": 0 }
    }
  }
}
```

### Emotes

| Key | Default | Range | |
|---|---|---|---|
| `emotes.land` | `true` | `true` or `false` | Emotes land on the bottom edge and [pile up](features.md#where-they-land) for a few seconds. Off, they fall past it. |
| `emotes.channel` | `true` | `true` or `false` | Effects use your channel's own emotes until chat has sent enough. Needs [Chatwright 2.3 or later](features.md#your-channels-own-emotes). |
| `emotes.chat` | `false` | `true` or `false` | A chat message with emotes sets off a small burst on `/emotes`. |
| `emotes.chat_cooldown` | `10` | 0–3600 | Seconds between those bursts, for everyone together. |

### Questwright

| Key | Default | Range | |
|---|---|---|---|
| `questwright.url` | `""` | an `http` or `https` URL | The world's address, ending in `/w/<id>`. No login, `?` or `#` in it. Empty is off. |
| `questwright.token` | `""` | no spaces | The world's stream token. Needed with the address. It's a password: the settings page never shows it again, but it's in this file in plain text. |
| `questwright.heroes` | `30` | 0–300 | The most heroes who aren't chatting. They only get the room chatters leave under `avatars.max_avatars`. |
| `questwright.levels` | `false` | `true` or `false` | Show levels on name tags. Questwright's leaderboard is public, so a level can give away which hero is whose. |

### Viewer panel

Where viewers change their avatar from a web page. It takes a relay, and [viewer-panel.md](viewer-panel.md) has the setup.

| Key | Default | Values | |
|---|---|---|---|
| `panel.url` | `""` | an `https` URL | The page viewers open, ending in `/c/<channel>`. Empty is off. |
| `panel.key` | `""` | no spaces | The channel's key on the relay. Needed with the address. It's a password: the settings page never shows it again, but it's in this file in plain text. |

## What flags override

The full list of flags is in [setup.md](setup.md#options). These are the ones that beat `config.json`, and the settings page says so when they do:

| Flag | What it overrides |
|---|---|
| `-castwright` | everything under `source`; it needs `-castwright-token-file` with it |
| `-chatwright`, or the old `-duplexchat` | everything under `source`, `source.castwright` included |
| `-demo` | `source`, `questwright` and `panel` aren't read. `avatars.spawn` is everyone, `avatars.max_avatars` makes room for them all, `avatars.idle_minutes` is at least 10 and `avatars.raid_minutes` at most 2. |

- **Castwright starting spritewright as a plugin** overrides `source` too. It passes the address and token in the environment, and wins over `-chatwright`.
- **`-castwright-token-file` alone does nothing** when you run spritewright by hand. It goes with `-castwright`.
- **`-addr`, `-public-url`, `-config`, `-db` and `-packs`** have no key in the file. They're flags only.

What you save while a flag is in charge is still saved. It applies once the flag's gone.

## Browser source options

These go on the end of the URL in OBS, not in `config.json`. So `http://127.0.0.1:3232/?scale=4&ground=40` draws bigger avatars standing a little higher.

The overlay, `http://127.0.0.1:3232/` — or `plugin://spritewright/overlay` under Castwright. Make it as wide as your canvas and as tall as you want avatars to be able to jump and talk; the bottom 300 px of a 1920×1080 scene is plenty.

| Option | Default | |
|---|---|---|
| `scale` | `3` | how many screen pixels per sprite pixel, 1–10 |
| `ground` | `8` | where the ground line is, in pixels up from the bottom, 0–2000 |
| `names` | on | `names=0` hides name tags |
| `bubbles` | on | `bubbles=0` hides chat bubbles |
| `fps` | every frame | `fps=20` draws at most 20 frames a second, 10–60, to go easier on a busy machine |
| `stats` | off | `stats=1` shows the frame rate |

The emote effects, `http://127.0.0.1:3232/emotes`:

| Option | Default | |
|---|---|---|
| `scale` | `1` | `scale=1.5` makes every emote half as big again, 0.25–4 |
| `animate` | on | `animate=0` keeps animated emotes on their first frame, for slower machines |
| `fps` | every frame | `fps=20` draws at most 20 frames a second, 10–60, to go easier on a busy machine |
| `stats` | off | `stats=1` shows the frame rate |

## Who can change them

Only this machine, from the settings page itself. Other sites, other computers and anything behind a proxy get turned away — [how-it-works.md](how-it-works.md#security) has the rules.
