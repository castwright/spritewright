# Contributing

Bug reports from real streams, fixes, features and art are all welcome. Start with an issue: pick one or [open one](https://github.com/castwright/spritewright/issues) before you write code, so the scope's settled first. [How it works](docs/how-it-works.md) is the map of the code.

## What you need

- Go 1.27 or newer
- Node 22 or newer
- Git, and `make` if you want the shortcuts

## Build and try it

```bash
make build                # the overlay, then the binary with the overlay in it
./spritewright -demo 20   # 20 made-up chatters, no accounts needed
```

Open `http://127.0.0.1:3232/`, `/emotes` and `/settings`. After changing anything in `overlay/`, build again: the pages are inside the binary. The demo doesn't open the viewer database, but Save on the settings page does write `config.json`. Pass `-config` with a throwaway path if you care about yours.

## Test and lint

```bash
make test           # go vet, the Go tests, the overlay's type check and tests
make browser-test   # opens the overlay in a real browser
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run
```

CI also checks `gofmt`, that `go.mod` is tidy, the race detector and known vulnerabilities, and runs the Go tests on Linux, Windows and macOS. So:

- **Every behaviour gets a test**, and tests don't sleep, use the network or depend on map order. Pass the clock in.
- **Windows checks out with CRLF** and uses `\` in paths. Don't compare raw file text or hardcode `/`.
- **The docs are tested too.** A `config.json` key, default or range that isn't in [docs/settings.md](docs/settings.md) fails, and so does a broken link between the docs.

An existing `config.json`, viewer database and overlay URL have to keep working. New dependencies need a good reason — bring it up in the issue.

## Commits

CI checks two things on every commit.

**A DCO sign-off.** `-s` adds it. It says you wrote the change, or have the right to submit it under this project's license — that's the [Developer Certificate of Origin](https://developercertificate.org/).

**A [Conventional Commits](https://www.conventionalcommits.org/) subject**: `type(scope): subject`. The types are `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore` and `revert`. The scope's optional.

```bash
git commit -s -m "feat(commands): add !wave (#123)"
```

Keep it to one line; the why goes in the PR. Forgot the sign-off? `git rebase --signoff main` fixes the whole branch.

## Branches and PRs

- **Branch from an up-to-date `main`**, named `<type>/<slug>` with the issue number up front when there is one: `fix/66-raid-party-zero`.
- **One issue per PR.** Something else broken along the way gets its own issue.
- **The PR title is a Conventional Commit too.** CI checks that as well.
- **PRs merge with a merge commit.** No squash, no rebase, so your commits land as you wrote them.

**Releases are automatic.** Merging a `feat` or `fix` to `main` opens a release PR, which merges itself, tags the version and builds the downloads. Its notes list each `feat` and `fix` commit by subject, so write those for the person running it. A release with a `feat` in it is also posted to Discord. Don't tag, and don't edit `CHANGELOG.md`.

## Adding an effect

**On an avatar** (sparkle, confetti): add it to `DefaultEffects` in `internal/avatars/events.go`. It's numbers and colours, so the overlay needs nothing, and the settings page lists it by itself. To play it on an event out of the box, set it in `DefaultEventEffects` in the same file. Add it to [docs/settings.md](docs/settings.md).

**On the whole canvas** (rain, firework):

1. Name it in `Presets` and size it in `Plan`, in `internal/emotes/plan.go`.
2. Draw it in `overlay/src/emoteModel.ts`, and add its name to `EmoteBurst` in `overlay/src/wire.ts`.
3. Offer it to Castwright in `castwright/castwright-plugin.toml`. A test fails until the two lists match.
4. Add it to [docs/features.md](docs/features.md#emote-effects) and the actions in [docs/setup.md](docs/setup.md#emote-effects-from-castwright).

## Adding a command

1. Give it an id and defaults in `internal/commands/commands.go`.
2. Run it from `run` in `internal/commands/handler.go`. What the avatar does goes in `internal/avatars` — `moves.go` has `!dance`, `!hug` and `!sit` to copy from.
3. If it needs a new avatar state, add it to `internal/wire/wire.go` and `overlay/src/wire.ts` together, and draw it in `overlay/src/model.ts` from the animations every pack has.
4. Add it to the tables in the [README](README.md#chat-commands) and [docs/settings.md](docs/settings.md#command-defaults).

The settings page lists it by itself, and old config files get it with its defaults.

## Adding a sprite pack

Your own pack doesn't need a PR. It's a folder: [docs/sprite-packs.md](docs/sprite-packs.md) has the format, and `./spritewright pack check <folder>` checks it.

The built-in `default` pack is drawn by code. Change `internal/pack/defaultpack/draw.go`, run `go generate ./internal/pack/defaultpack`, and commit the PNGs with it.

**If you draw:** the `default` pack's characters are placeholders, and real pixel art for them is [#14](https://github.com/castwright/spritewright/issues/14). Say hello there before you start.

## License

Spritewright is [AGPL-3.0](LICENSE), and so is what you contribute. The built-in art is CC0.
