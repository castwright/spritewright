# Sprite packs

A sprite pack is a folder: a `pack.json` manifest and one PNG sprite sheet per avatar. Spritewright ships with seven: `default`, `cats`, `dogs`, `knight`, `mimic`, `monsters`, and `questwright` for hero looks. It loads more from a `packs/` folder next to the binary — one subfolder per pack, named with the pack's id (lowercase letters, digits and dashes).

**To put your own avatars on stream,** restart spritewright so it loads the folder, then tick the pack under *Sprite packs* on the settings page. New viewers and `!avatar` draw from every pack that's ticked. Out of the box that's `default` alone; untick it to use only yours. A folder named `default` replaces the built-in pack, and `questwright` replaces the hero looks, which can't be ticked.

- **Two packs, same avatar name:** `!avatar pack/name` picks one, like `!avatar my-pack/knight`. The name alone gets the one from `default`, or else from the first pack alphabetically.
- **Turning a pack off** changes anyone on screen who's wearing it. Their saved pick stays in the database and comes back when the pack does.
- **Turning a pack on** leaves everyone on screen as they are, unless they'd saved a pick from it. Viewers without a saved pick may get a different avatar next time they show up, because there are more to draw from.
- **A pack that's ticked but not there** is skipped. With no usable pack left, everyone gets `default`.

Check a pack before you share it:

```bash
./spritewright pack check packs/my-pack
```

It reads the manifest strictly, opens every sheet, and tells you about anything off: a sheet too small for its animations, an empty frame, a missing license. Errors stop a pack loading; warnings don't. Spritewright runs the same check on start and skips a pack with errors.

## The sheet

Every avatar in a pack uses the same layout:

- **One animation per row, frames left to right.** A row's frames don't have to fill the width; the sheet just has to be wide enough for the longest animation.
- **Every frame is the same size** — the pack's `frame` width and height.
- **Characters face right.** The overlay mirrors them when they walk left.
- **Transparent background.** A frame that's entirely transparent is an error; it's almost always a layout mistake.
- **Pixel art scales with nearest-neighbour**, so draw at the size you mean and let the overlay scale it up.

The **anchor** is the pixel in a frame where the feet touch the ground. The overlay lines it up with the ground line, so a character can float in a jump frame without anything moving.

## Animations

| Name | Needed | Played when |
|---|---|---|
| `idle` | yes | standing around |
| `walk` | yes | wandering |
| `jump` | no | `!jump`, a raid arrival; without it, `idle` hops |
| `fall` | no | coming back down; falls back to `jump`, then `idle`, which comes down from the hop |
| `attack` | no | `!attack`; falls back to `idle` |
| `sit` | no | sitting down, on `!sit` or by itself now and then; without it, `idle` gets squashed |
| `stand` | no | getting back up, once; without it, it's straight to `idle` |
| `dance` | no | `!dance`; without it, `walk` hops from side to side |
| `hug` | no | `!hug`, on both of them; without it, `idle` leans in |

Each has a `row`, a number of `frames`, a speed in `fps` and whether it `loop`s. Two animations can share a row. One that doesn't loop holds its last frame, so draw `sit` as the way down, ending seated — or loop it if you've only drawn the sitting.

## pack.json

```json
{
  "$schema": "https://raw.githubusercontent.com/castwright/spritewright/main/schemas/pack.schema.json",
  "format": 0,
  "name": "My pack",
  "author": "Your name",
  "license": "CC-BY-4.0",
  "homepage": "https://example.com",
  "frame": { "width": 32, "height": 32 },
  "anchor": { "x": 16, "y": 31 },
  "animations": {
    "idle":   { "row": 0, "frames": 4, "fps": 4,  "loop": true },
    "walk":   { "row": 1, "frames": 6, "fps": 10, "loop": true },
    "jump":   { "row": 2, "frames": 4, "fps": 10 },
    "fall":   { "row": 3, "frames": 2, "fps": 6,  "loop": true },
    "attack": { "row": 4, "frames": 4, "fps": 12 }
  },
  "avatars": [
    { "id": "knight", "name": "Knight", "sheet": "knight.png" },
    { "id": "wizard", "name": "Wizard", "sheet": "wizard.png" },
    { "id": "giant", "name": "Giant", "sheet": "giant.png", "scale": 2, "speed": 0.5 }
  ]
}
```

- `format` is `0`. A later format gets a new number, and a spritewright that doesn't know it says so instead of guessing.
- `scale` and `speed` are optional, per avatar: how big it's drawn and how fast it walks, times everyone else. Both are 0.25 to 4, and 1 when you leave them out. Whole-number scales keep pixels even; others can look a little ragged.
- `license` is an SPDX id. The built-in pack is `CC0-1.0`; anything you're allowed to share works for your own.
- Unknown keys are errors, so a typo doesn't quietly do nothing. [`schemas/pack.schema.json`](https://github.com/castwright/spritewright/blob/main/schemas/pack.schema.json) is the same rules as a JSON Schema, for editors.
- `palettes` is optional, per avatar: the same sheet in [other colors](#palettes).
- Limits: frames up to 512×512, 64 frames per animation, 60 fps, 200 avatars, 4 MiB per sheet. Keep sheets under 2 MiB if you use the [viewer panel](viewer-panel.md): bigger ones work on stream, but viewers don't get a picture to pick from.

Only `pack.json` and the sheets it names are served to the overlay; anything else in the folder stays put.

## Palettes

One sheet, more than one coloring. List the colors to swap on the avatar, and each palette becomes a look viewers can pick:

```json
{
  "id": "knight", "name": "Knight", "sheet": "knight.png",
  "palettes": [
    { "id": "red", "name": "Red", "colors": { "#3b5dc9": "#b13e53", "#29366f": "#5d275d" } },
    { "id": "gold", "name": "Gold", "colors": { "#3b5dc9": "#ffcd75", "#29366f": "#ef7d57" } }
  ]
}
```

That's `!avatar knight red` in chat, or a picture of its own in the viewer panel. `!avatars` lists it as `knight (red, gold)`, or only `knight` when the list is too long for a bubble.

- **Colors match exactly**, `#rrggbb` on the sheet to `#rrggbb` on stream. Shading is separate colors, so list each shade. Art with soft edges or gradients has too many to list; it needs a second sheet instead.
- **See-through stays see-through.** A half-transparent pixel gets the new color at the same strength.
- **Everything else is shared:** the animations, `scale` and `speed`.
- **A new viewer can get one.** The avatar's picked first and its coloring second, so ten palettes don't make an avatar turn up ten times as often.
- **Saved picks go by name.** `knight-red` is what's remembered, so renaming a palette's `id` drops it for anyone wearing it.
- **Each palette counts toward the 200 avatars**, and `knight-red` can't also be another avatar's id.

`pack check` warns about a color that isn't on the sheet, which is usually a typo or a shade the art program rounded.

## Hats

Twenty hats come with spritewright: crown, top hat, party, wizard, cowboy, beanie, santa, halo, propeller, hard hat, chef, viking, pirate, graduation, bunny, flowers, headphones, cone, jester and rubber duck. Viewers put one on with `!hat crown`, or from the panel, and it's saved with their avatar. Pick another avatar and the hat comes along. `!hat` on its own names as many as fit in a bubble and says how many more there are; the panel shows them all.

Every built-in avatar can wear them. Yours can too, once the pack says where its head is:

```json
{
  "id": "knight", "name": "Knight", "sheet": "knight.png",
  "head": {
    "width": 14,
    "tops": {
      "idle": [[16, 4], [16, 4], [16, 5], [16, 5]],
      "walk": [[17, 4], [17, 5], [17, 4], [17, 4], [17, 5], [17, 4]]
    }
  }
}
```

- **`tops` has a point for every frame** of every animation in the pack: `[x, y]` from the frame's top left, in the middle of the top of the head. The hat sits there, a little over the brow.
- **`width` is roughly how wide the head is.** Up to 9 pixels gets the small hats, made for cats.
- **Tall hats don't get cut off.** Spritewright adds room above the frame.
- **Palettes share the head.** A gold knight wears the same hats.
- **No `head`, no hats.** That's fine: `!hat` says so, and the panel doesn't offer any.

The hats are text in [`internal/pack/hats/hats.go`](https://github.com/castwright/spritewright/blob/main/internal/pack/hats/hats.go), a character to a pixel. Adding one means drawing it twice, big and small, and a line in the list.

## Coming from Stream Avatars

`pack import` turns your Stream Avatars sprite sheets into a pack. It reads files you already have — nothing's downloaded, and the source folder is never written to.

1. In Stream Avatars, click the folder icon on the top bar. The `avatars` folder in there has one PNG per avatar.
2. Look up the avatar's **Width : Height** under Avatars & Gears.
3. Run it with that size and a new folder for the pack:

```bash
./spritewright pack import -frame 32x32 path/to/avatars packs/my-avatars
```

4. Restart spritewright and tick the pack under *Sprite packs* on the settings page.

The pack folder can't exist yet, unless it's empty. If something goes wrong, you don't get half a pack.

**You give the frame size because spritewright can't read it.** Stream Avatars keeps it in its own settings file, along with speeds and custom animation names, and that file's format isn't public. A pack has one frame size, so if your avatars don't all match, copy the ones that do into their own folder and import each folder separately. A sheet that doesn't divide evenly into frames is skipped and listed. One that divides evenly at the wrong size isn't caught, so look at the result.

| Stream Avatars row | Becomes |
|---|---|
| 1, idle | `idle` |
| 2, run | `walk` |
| 3, sit | `sit` |
| 4, stand | `stand` |
| 5, jump | `jump` |
| 6 and up, custom | `attack`, `fall`, `dance` or `hug`, with `-attack 6`, `-fall 7`, `-dance 8`, `-hug 9` (whichever rows yours are) |

- **Everything plays at one speed**, 9 fps unless you pass `-fps`. Tune each animation in `pack.json` after.
- **Sit and stand are read as sitting down and getting up,** each played once. Stream Avatars' docs don't say. If yours is a sitting loop, set `"loop": true` on `sit` in `pack.json`.
- **Short animations get filled out.** Every avatar in a pack shares one frame count per animation, so a shorter loop repeats and a shorter jump holds its last frame.
- **Feet go on the bottom edge of the frame**, which is where Stream Avatars sheets usually have them. Move `anchor` if yours float.
- **Scale and move speed don't come along,** because they're in that settings file too. Set `scale` and `speed` per avatar in `pack.json`. Both are times 1; Stream Avatars' normal move speed is 10, so its 5 is about `0.5` here.
- **Color palettes don't come along,** because their format isn't public either. Type them in as [palettes](#palettes).
- **Gear and collision boxes don't come along.** For hats, [say where the head is](#hats) and use the ones here. Neither does a `.zip` export — import the PNGs.

`author` and `license` come out as `FILL ME IN` and `LicenseRef-FILL-ME-IN`. The pack loads like that, but fill them in before it goes anywhere: plenty of avatars aren't yours to share.

The row layout is from [Stream Avatars' own docs](https://docs.streamavatars.com/stream-avatars/content-creating/creating-avatars). It's tested with made-up sheets in that layout, not with real avatars yet, so if one of yours comes out wrong, open an issue with its sheet size and frame size.

## The built-in packs

These come with spritewright. All but `dogs` have [palettes](#palettes) too: a blue black cat, a gold knight, a red goblin. Only `default` is on to start with: tick the others under *Sprite packs* on the settings page.

| Pack | Who's in it |
|---|---|
| `default` | Slime, berry, frost, bot, ghost, toadstool, duck, frog, cactus, pumpkin, toast, penguin, snail, octopus, coffee, crab, bee, cupcake, fishbowl, UFO and speaker, each in two more colors |
| `cats` | Ginger, black, siamese, sphynx, fluffy, tabby |
| `dogs` | Golden retriever, akita, Great Dane, schnauzer, Saint Bernard, Siberian husky |
| `knight` | A knight |
| `mimic` | A treasure chest with teeth |
| `monsters` | Skeleton, mushroom, goblin, flying eye, rat, green slime, bat |

Everything but `default` is by [LuizMelo](https://luizmelo.itch.io), who made it public domain (CC0): [cats](https://luizmelo.itch.io/pet-cat-pack), [dogs](https://luizmelo.itch.io/pet-dogs-pack), [knight](https://luizmelo.itch.io/hero-knight), and the monsters from [one](https://luizmelo.itch.io/monsters-creatures-fantasy) and [two](https://luizmelo.itch.io/monsters-creatures-fantasy-2), which is where the mimic's from. If you like them, buy LuizMelo a coffee there. We rearranged the sheets and added the extra colorings.

A folder in `packs/` with the same name replaces a built-in pack.

`internal/pack/defaultpack` draws the `default` characters in code, so they're CC0 by construction and anyone can change them: edit `characters.go`, run `go generate ./internal/pack/defaultpack`, and commit the PNGs with it. A test fails if they drift apart. Adding one is a function and a line in the list. If you'd rather draw by hand, a pack of your own is welcome too.

`questwright` has a hero look for each [Questwright](https://github.com/castwright/questwright) class: bard, cleric, fighter, ranger, rogue and wizard, plus an adventurer for anything else. `!avatar` doesn't offer them, because the look means you're playing that class. [Setting that up](setup.md#questwright-heroes) takes your world's address and a token. The art is Questwright's own CC0 placeholder set at double size.
