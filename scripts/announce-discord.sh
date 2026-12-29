#!/usr/bin/env bash
# Announce a release's new features in Discord, or check that the webhook works
# without posting anything.
#
#   scripts/announce-discord.sh post v1.2.3
#   scripts/announce-discord.sh check
#
# A release with only fixes isn't announced: there can be several a day.
#
# DISCORD_RELEASES_WEBHOOK is the webhook's address. Unset means there's
# nothing to announce to (forks), and that's not an error. The address is a
# secret: anyone who has it can post. So it goes to curl on stdin, never in its
# arguments, and nothing here prints it.
#
# post reads the release with gh, so it needs GH_TOKEN and GH_REPO. It doesn't
# retry: a timeout can hide a post that worked, and two announcements are worse
# than a failed job you can run again.
#
# From Burnwright's scripts/release/announce-discord.sh.
set -euo pipefail

die() { echo "::error::$*" >&2; exit 1; }

mode="${1:-}"
tag="${2:-}"
case "$mode" in
  post) [ -n "$tag" ] || die "usage: $0 post <tag>" ;;
  check) ;;
  *) die "usage: $0 post <tag> | check" ;;
esac

webhook="${DISCORD_RELEASES_WEBHOOK:-}"
if [ -z "$webhook" ]; then
  echo "::notice::DISCORD_RELEASES_WEBHOOK isn't set, so nothing goes to Discord."
  exit 0
fi
[[ "$webhook" =~ ^https://(discord|discordapp)\.com/api/webhooks/[0-9]+/[A-Za-z0-9_-]+$ ]] ||
  die "DISCORD_RELEASES_WEBHOOK isn't a Discord webhook address."

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# call <query> <curl args...>: prints the HTTP status, leaves the answer in
# $work/answer.
call() {
  local query="$1"
  shift
  printf 'url = "%s%s"\n' "$webhook" "$query" |
    curl --config - --silent --show-error --max-time 30 \
      --output "$work/answer" --write-out '%{http_code}' "$@"
}

if [ "$mode" = check ]; then
  # Discord answers with the webhook's details, address included. Don't print it.
  status=$(call "") || die "Couldn't reach Discord."
  [ "$status" = 200 ] || die "Discord doesn't know this webhook (HTTP $status)."
  echo "The Discord webhook works. Nothing was posted."
  exit 0
fi

gh release view "$tag" --json body,url,isDraft,isPrerelease > "$work/release.json"
if [ "$(jq '.isDraft or .isPrerelease' "$work/release.json")" = true ]; then
  echo "::notice::$tag is a draft or a pre-release, so it isn't announced."
  exit 0
fi

# The lines under "Features" in release-please's notes, without the scope and
# the links after them, and cut between lines if there are a lot. The cut reads
# on to the end: stopping early would fail whatever's still writing to it.
jq -r .body "$work/release.json" | tr -d '\r' |
  awk '/^##/ { on = /^### Features/; next } on && /^\* /' |
  sed -E -e 's/^\* (\*\*[^*]+:\*\* )?/• /' -e 's/( \(\[[^]]*\]\([^)]*\)\)|, closes \[[^]]*\]\([^)]*\))+$//' |
  awk '{ size += length($0) + 1; if (size > 1500) { if (!cut) print "…"; cut = 1; next } print }' > "$work/features"
if [ ! -s "$work/features" ]; then
  echo "::notice::$tag has no new features in its notes, so it isn't announced."
  exit 0
fi

jq -n --arg tag "$tag" --rawfile features "$work/features" --slurpfile release "$work/release.json" '{
  allowed_mentions: { parse: [] },
  embeds: [{
    title: "Spritewright \($tag)",
    url: $release[0].url,
    description: ($features + "\n[Notes and downloads](\($release[0].url))")
  }]
}' > "$work/message.json"

# wait=true makes Discord say whether the message really went out.
status=$(call "?wait=true" --header 'Content-Type: application/json' --data-binary "@$work/message.json") ||
  die "Couldn't tell if Discord got the announcement. Look in the channel before running this again."
[ "$status" = 200 ] ||
  die "Discord refused the announcement (HTTP $status): $(jq -r '.message // empty' "$work/answer" 2>/dev/null || true)"
echo "Announced $tag on Discord."
