#!/usr/bin/env bash
# Tests scripts/dispatch-run.sh against a stand-in gh.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export GITHUB_REPOSITORY=o/r WAIT_PAUSE=0 FAKE="$tmp"
cat > "$tmp/gh" <<'GH'
#!/usr/bin/env bash
if [[ "$*" == *"/dispatches"* ]]; then
  printf '%s\n' "$@" > "$FAKE/sent"
  cat "$FAKE/id"
  exit 0
fi
# Looking the run up: fails until it has been asked often enough.
echo x >> "$FAKE/looks"
[[ $(wc -l < "$FAKE/looks") -gt $(cat "$FAKE/hidden") ]]
GH
chmod +x "$tmp/gh"
export PATH="$tmp:$PATH"

failed=0
check() { # name, want output, id GitHub answers with, lookups that fail first
  local got
  echo "$3" > "$tmp/id"; echo "$4" > "$tmp/hidden"; : > "$tmp/looks"
  got=$("$here/dispatch-run.sh" ci.yml main "title=chore(main): release a=b" 2>/dev/null) || got=fail
  if [[ "$got" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: got $got, want $2"; failed=1; fi
}
check "prints the id" 42 42 0
check "waits for the run to show up" 42 42 3
check "no id" fail "" 0
check "the run never shows up" fail 42 99
if grep -qxF 'inputs[title]=chore(main): release a=b' "$tmp/sent"; then
  echo "ok   inputs are passed whole"
else
  echo "FAIL inputs are passed whole"; failed=1
fi
exit "$failed"
