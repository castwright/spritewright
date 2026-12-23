#!/usr/bin/env bash
# Tests scripts/wait-for-run.sh against a stand-in gh.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export GITHUB_REPOSITORY=o/r WAIT_PAUSE=0 FAKE="$tmp"
cat > "$tmp/gh" <<'EOF'
#!/usr/bin/env bash
case "$1 $2" in
  "run watch") exit 1 ;; # its exit status isn't what decides
  "run view") # the next state, then the last one for good
    head -n 1 "$FAKE/states"
    if [[ $(wc -l < "$FAKE/states") -gt 1 ]]; then
      tail -n +2 "$FAKE/states" > "$FAKE/rest"; mv "$FAKE/rest" "$FAKE/states"
    fi ;;
  "run rerun") echo x >> "$FAKE/reruns" ;;
  api*) cat "$FAKE/ran" ;;
esac
EOF
chmod +x "$tmp/gh"
export PATH="$tmp:$PATH"

failed=0
check() { # name, want result, want reruns, jobs that ran and failed, states...
  local name=$1 want="$2 $3" got=pass
  echo "$4" > "$tmp/ran"; : > "$tmp/reruns"
  shift 4
  printf '%s\n' "$@" > "$tmp/states"
  "$here/wait-for-run.sh" 1 > /dev/null || got=fail
  got="$got $(wc -l < "$tmp/reruns" | tr -d ' ')"
  if [[ "$got" == "$want" ]]; then echo "ok   $name"; else echo "FAIL $name: got $got, want $want"; failed=1; fi
}
check "green" pass 0 0 "completed success"
check "no runner once" pass 1 0 "completed failure" "completed success"
check "the watch dropped" pass 0 0 "in_progress " "completed success"
check "a real failure" fail 0 1 "completed failure"
check "never a runner" fail 3 0 "completed failure"
exit "$failed"
