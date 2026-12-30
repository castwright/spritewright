#!/usr/bin/env bash
# Apply the example Kubernetes manifests to a throwaway cluster and check them:
# scripts/kube-test.sh <image>
# Needs docker, kind, kubectl and jq. The cluster gets its own kubeconfig, so
# this can't touch one you already have.
set -euo pipefail

image="${1:?image}"
here="$(cd "$(dirname "$0")/.." && pwd)"
cluster="spritewright-test-$$"
tmp="$(mktemp -d)"
export KUBECONFIG="$tmp/kubeconfig"
forward=
trap '[[ -z "$forward" ]] || kill "$forward" 2>/dev/null || true; kind delete cluster --name "$cluster" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT

fail() {
  echo "FAIL  $*" >&2
  kubectl get pods,pvc,events -A >&2 || true
  for ns in spritewright spritewright-relay; do kubectl -n "$ns" logs "deploy/$ns" --tail 50 >&2 || true; done
  exit 1
}

# The manifests as they ship, with the image under test in place of the
# published one.
manifest() {
  sed "s|image: ghcr.io/castwright/spritewright:latest|image: $image|" "$here/packaging/kubernetes/$1" >"$tmp/$1"
  grep -q "image: $image\$" "$tmp/$1" || fail "$1 no longer uses the image this swaps out"
  echo "$tmp/$1"
}

# As docs/containers.md says to open the settings page.
forward() {
  kubectl -n spritewright port-forward deploy/spritewright 3232 >"$tmp/forward.log" 2>&1 &
  forward=$!
  for _ in $(seq 50); do
    curl -fsS -o /dev/null http://127.0.0.1:3232/healthz 2>/dev/null && return
    sleep 0.2
  done
  cat "$tmp/forward.log" >&2
  fail "no answer through the port-forward"
}
unforward() { kill "$forward"; wait "$forward" 2>/dev/null || true; forward=; }

# Through the Service, by its port name. A pod can be ready a moment before its
# Service knows about it.
through_service() {
  for _ in $(seq 30); do
    kubectl get --raw "/api/v1/namespaces/$1/services/$1:http/proxy/healthz" >/dev/null 2>"$tmp/service.log" && return
    sleep 0.5
  done
  cat "$tmp/service.log" >&2
  fail "the $1 Service doesn't reach its pod"
}

kind create cluster --name "$cluster" --wait 120s
[[ "$(kubectl config current-context)" == "kind-$cluster" ]] || fail "not on the throwaway cluster"
kind load docker-image "$image" --name "$cluster"

kubectl create namespace spritewright
kubectl -n spritewright apply -f "$(manifest spritewright.yaml)"
kubectl -n spritewright rollout status deploy/spritewright --timeout 120s || fail "spritewright never got ready"
through_service spritewright
echo "ok    spritewright.yaml applies, and the Service reaches it"

# Something to lose: a viewer and a setting.
viewers='{"format":1,"viewers":[{"id":"twitch:kube-test","color":"#ff0000","first_seen":"2026-01-01T00:00:00Z","last_seen":"2026-01-01T00:00:00Z"}]}'
kubectl -n spritewright exec -i deploy/spritewright -- /spritewright viewers import -db /data/spritewright.db <<<"$viewers" >/dev/null || fail "couldn't import a viewer"
forward
most="$(curl -fsS http://127.0.0.1:3232/api/settings | jq '.settings.avatars.max_avatars - 1')"
curl -fsS http://127.0.0.1:3232/api/settings | jq ".settings | .avatars.max_avatars = $most" |
  curl -sS -X PUT -H 'Content-Type: application/json' -H 'X-Spritewright: 1' --data-binary @- http://127.0.0.1:3232/api/settings |
  jq -e .ok >/dev/null || fail "couldn't save a setting through the port-forward"
unforward

before="$(kubectl -n spritewright get pod -l app.kubernetes.io/name=spritewright -o jsonpath='{.items[0].metadata.uid}')"
kubectl -n spritewright rollout restart deploy/spritewright
kubectl -n spritewright rollout status deploy/spritewright --timeout 120s || fail "spritewright didn't come back"
after="$(kubectl -n spritewright get pod -l app.kubernetes.io/name=spritewright -o jsonpath='{.items[0].metadata.uid}')"
[[ "$before" != "$after" ]] || fail "the restart kept the same pod"
[[ "$(kubectl -n spritewright exec deploy/spritewright -- /spritewright viewers export -db /data/spritewright.db)" == *kube-test* ]] || fail "a new pod lost the saved viewer"
forward
[[ "$(curl -fsS http://127.0.0.1:3232/api/settings | jq .settings.avatars.max_avatars)" == "$most" ]] || fail "a new pod lost the saved setting"
unforward
echo "ok    a new pod kept the saved viewer and setting"

kubectl create namespace spritewright-relay
kubectl -n spritewright-relay create secret generic spritewright-relay \
  --from-literal=SPRITEWRIGHT_SESSION_KEY="$(openssl rand -hex 32)" \
  --from-literal=CHANNEL_KEY="$(openssl rand -hex 32)" \
  --from-literal=TWITCH_CLIENT_SECRET=not-a-real-one
kubectl -n spritewright-relay apply -f "$(manifest relay.yaml)"
kubectl -n spritewright-relay rollout status deploy/spritewright-relay --timeout 120s || fail "the relay never got ready"
through_service spritewright-relay
echo "ok    relay.yaml applies, and the Service reaches it"
