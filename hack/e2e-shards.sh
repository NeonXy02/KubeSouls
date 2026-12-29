#!/usr/bin/env bash
# The end-to-end test, split between several games on the same cluster, each
# with its own two namespaces. It takes a few minutes instead of a quarter of
# an hour, and leaves no game behind.
#
#	SHARDS=5 HARD=10 CLUSTER=kubesouls hack/e2e-shards.sh
#
# HARD is how many On-Call shifts of difficulty 3 to 5 to play, besides one for
# each fault.
set -uo pipefail
cd "$(dirname "$0")/.."
cluster=${CLUSTER:-kubesouls} shards=${SHARDS:-5}
export KUBECONFIG="$PWD/.kubeconfig"
[ "$cluster" = kubesouls ] || KUBECONFIG="$KUBECONFIG-$cluster"
logs=$(mktemp -d)
cleanup() {
  for i in $(seq "$shards"); do helm uninstall "e2e$i" --wait --timeout 3m >/dev/null 2>&1 & done
  wait
  rm -rf "$logs"
}
trap cleanup EXIT

# Every fault alone, then hard shifts with several of them.
{ hack/go.sh run ./cmd/oncall -each && hack/go.sh run ./cmd/oncall -count "${HARD:-10}"; } >"$logs/shifts" || exit 1

shard() {
  helm upgrade --install "e2e$1" charts/kubesouls --wait --timeout 3m --set unlockMissions=true ${HELM_ARGS:-} \
    --set "namespaces.system=e2e$1-system,namespaces.arena=e2e$1-arena" >/dev/null &&
    SHIFTS="$logs/shifts" RELEASE="e2e$1" SHARD="$1/$shards" E2E_PORT="$((18100 + $1))" hack/e2e.sh
}
pids=()
for i in $(seq "$shards"); do shard "$i" >"$logs/$i" 2>&1 & pids+=($!); done
failed=0
for i in $(seq "$shards"); do
  wait "${pids[$((i - 1))]}" || { failed=1; echo "shard $i failed"; }
  sed "s/^/[$i] /" "$logs/$i"
done
exit $failed
