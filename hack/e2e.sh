#!/usr/bin/env bash
# Checks the installed game on the dedicated cluster. For each mission: the
# checks fail after setup, pass after the solution, and the reset leaves an
# empty arena. Also checks the player's permissions, quotas and saves.
#
#	RELEASE=name  the installed release, with namespaces name-system and name-arena
#	SHARD=2/5     only every fifth mission, from the second: see e2e-shards.sh
#	ONLY=regex    only the missions that match
#	SHIFTS=file   also On-Call shifts, one JSON line each: see server/cmd/oncall
set -euo pipefail
cd "$(dirname "$0")/.."
cluster=${CLUSTER:-kubesouls}
export KUBECONFIG="$PWD/.kubeconfig"
[ "$cluster" = kubesouls ] || KUBECONFIG="$KUBECONFIG-$cluster"
[ "$(kubectl config current-context)" = "kind-$cluster" ] || { echo "not the kind cluster $cluster"; exit 1; }
release=${RELEASE:-kubesouls}
sys=$release-system arena=$release-arena port=${E2E_PORT:-18080} base=http://localhost:${E2E_PORT:-18080}
tmp=$(mktemp -d)
pf=
cleanup() { [ -z "$pf" ] || { kill "$pf" && wait "$pf"; } 2>/dev/null || true; rm -rf "$tmp"; }
trap cleanup EXIT

ok() { echo "ok    $*"; }
fail() { echo "FAIL  $*"; exit 1; }
forward() {
  [ -z "$pf" ] || { kill "$pf" 2>/dev/null || true; wait "$pf" 2>/dev/null || true; }
  kubectl -n $sys port-forward service/kubesouls "$port:80" >"$tmp/pf.log" 2>&1 & pf=$!
  for _ in $(seq 60); do curl -fs --max-time 2 "$base/healthz" >/dev/null 2>&1 && return; sleep 0.25; done
  fail "port-forward: $(cat "$tmp/pf.log")"
}
api() { curl -fsS --max-time 10 -b "$tmp/jar" -H "Origin: $base" "$@"; }
state() { api "$base/api/state"; }
wait_phase() { # phase [seconds]
  for _ in $(seq $((${2:-60} * 2))); do
    [ "$(state | jq -r .mission.phase)" = "$1" ] && return
    sleep 0.5
  done
  fail "phase is $(state | jq -c .mission), expected $1"
}
in_toolbox() { kubectl -n $sys exec -i toolbox-0 -- "$@"; }

forward
token=$(kubectl -n $sys get secret kubesouls-token -o jsonpath='{.data.token}' | base64 -d)
jq -n --arg token "$token" '{token: $token}' | curl -fsS -c "$tmp/jar" -H "Origin: $base" --data-binary @- "$base/api/login"
wait_phase idle 90
ok "preflight: $(state | jq -c .preflight)"

# The player's permissions.
for q in "list pods -n $sys" "get secrets -n $sys" "create pods -n default" "list nodes" "list namespaces" \
  "delete resourcequotas -n $arena" "patch limitranges -n $arena" "escalate roles -n $arena" "bind roles -n $arena" "create pods/exec -n $sys" \
  "impersonate serviceaccounts -n $sys" "impersonate users"; do
  # shellcheck disable=SC2086
  [ "$(in_toolbox kubectl auth can-i $q 2>/dev/null)" = no ] || fail "player can: $q"
done
denied=$(in_toolbox kubectl get pods -n default 2>&1 || true)
[[ $denied == *Forbidden* ]] || fail "player is not Forbidden outside the arena"
refused() { # text of the refusal, then a command for the toolbox
  local want=$1 out; shift
  out=$(in_toolbox "$@" 2>&1) && fail "accepted: $*"
  [[ $out == *"$want"* ]] || fail "refused for another reason: $* says $out"
}
refused "belongs to the game" kubectl delete networkpolicy kubesouls-base
refused "belongs to the game" kubectl delete networkpolicy kubesouls-ingress
refused "belongs to the game" kubectl delete networkpolicy --all --dry-run=server
refused "belongs to the game" kubectl delete rolebinding kubesouls-server
refused "belongs to the game" kubectl patch role kubesouls-server -p '{"rules":[]}'
refused "never opens its egress" kubectl apply -f - <<Y
{"apiVersion": "networking.k8s.io/v1", "kind": "NetworkPolicy", "metadata": {"name": "leak"}, "spec": {"podSelector": {}, "policyTypes": ["Egress"], "egress": [{}]}}
Y
refused "attempting to grant RBAC permissions not currently held" kubectl create role nodes --verb=get --resource=limitranges,pods/ephemeralcontainers
refused "orbidden" kubectl create rolebinding up --clusterrole=cluster-admin --serviceaccount="$arena:default"
ok "player is Forbidden outside the arena and cannot touch its guard rails"

# The shell: vi is the only editor, and colors never end up in a pipe.
in_toolbox vi --version | grep "VIM - Vi IMproved" >/dev/null || fail "vi is not vim"
in_toolbox sh -c 'command -v nano' >/dev/null && fail "nano is still there"
[ "$(in_toolbox sh -c 'printf "a: 1\n" >/tmp/v.yaml && vi -es -u /etc/vim/vimrc -c "e /tmp/v.yaml" -c "redir! > /tmp/v" -c "echo &ft g:colors_name" -c "redir END" -c "qa!" </dev/null >/dev/null 2>&1; tr -d "\n" </tmp/v; rm -f /tmp/v /tmp/v.yaml')" = "yaml kubesouls" ] || fail "vi has no colors for YAML"
[ "$(in_toolbox bash --rcfile /etc/kubesouls/bashrc -ic 'kubectl get networkpolicies -o name | grep -cx networkpolicy.networking.k8s.io/kubesouls-base' 2>/dev/null | tail -1)" = 1 ] || fail "kubectl adds colors in a pipe"
ok "vi colors YAML, and kubectl has no colors in a pipe"

# The server's permissions.
server=system:serviceaccount:$sys:server
kubectl auth can-i create pods/toolbox-0 --subresource=exec -n $sys --as=$server >/dev/null 2>&1 || fail "server cannot exec into toolbox-0"
kubectl auth can-i create pods --subresource=exec -n $sys --as=$server >/dev/null 2>&1 && fail "server can exec into any pod"
kubectl auth can-i get secrets -n $sys --as=$server >/dev/null 2>&1 && fail "server can read secrets"
kubectl auth can-i create pods/toolbox-guest-0 --subresource=exec -n $sys --as=$server >/dev/null 2>&1 || fail "server cannot exec into toolbox-guest-0"
kubectl auth can-i patch statefulsets/toolbox-guest --subresource=scale -n $sys --as=$server >/dev/null 2>&1 || kubectl auth can-i update statefulsets/toolbox-guest --subresource=scale -n $sys --as=$server >/dev/null 2>&1 || fail "server cannot start the toolbox of the guest"
for x in toolbox deployments/kubesouls; do
  case $x in toolbox) x=statefulsets/toolbox ;; esac
  for v in patch update; do kubectl auth can-i $v "$x" --subresource=scale -n $sys --as=$server >/dev/null 2>&1 && fail "server can scale $x"; done
done
[ -z "$(kubectl -n $sys get pod toolbox-guest-0 -o name --ignore-not-found)" ] || fail "there is a shell for a guest without a room"
ok "server can exec only into the two toolboxes, and scale only the one of the guest"

# Pod Security and quota.
kubectl -n $arena run evil --image=localhost/x --dry-run=server --overrides='{"spec":{"containers":[{"name":"evil","image":"localhost/x","securityContext":{"privileged":true}}]}}' >/dev/null 2>&1 && fail "privileged pod admitted"
kubectl -n $arena create service nodeport evil --tcp=80 >/dev/null 2>&1 && fail "NodePort admitted"
in_toolbox kubectl run plain --image=localhost/x --dry-run=server >/dev/null || fail "a plain kubectl run is refused"
ok "privileged pods and NodePorts are refused, a plain kubectl run is admitted"

IFS=/ read -r part parts <<<"${SHARD:-1/1}"
missions=$(api "$base/api/missions" | jq -r '.[].id' | grep -E "${ONLY:-.}" | awk -v p="$part" -v n="$parts" 'NR % n == p % n' || true)
if [ -n "${SHIFTS:-}" ]; then
  missions+=$'\n'$(jq -r .id "$SHIFTS" | grep -E "${ONLY:-.}" | awk -v p="$part" -v n="$parts" 'NR % n == p % n' || true)
fi
play() {
  local id=$1 begin solution name broken cpu mem left
  begin=$(date +%s) solution="charts/kubesouls/missions/$id/solution.sh" name=$id
  if [[ $id == oncall-* ]]; then
    solution="$tmp/$id.sh"
    jq -r --arg id "$id" 'select(.id == $id) | .solution' "$SHIFTS" >"$solution"
    name="$id ($(jq -r --arg id "$id" 'select(.id == $id) | .faults' "$SHIFTS"))"
  fi
  api -X POST "$base/api/missions/$id/start"
  wait_phase active 90
  # Give the healthy part time to come up, so the failure is the intended one.
  sleep 5
  broken=$(state)
  [ "$(jq -r .mission.phase <<<"$broken")" = active ] && [ "$(jq '.mission.checks | all' <<<"$broken")" = false ] || fail "$name: the checks pass before the solution"
  [ "$(jq -r '.mission.simulated // ""' <<<"$broken")" = "" ] || echo "note  $name: simulated"
  in_toolbox sh -s <"$solution" >"$tmp/solution.log" 2>&1 || fail "$name: the solution stopped: $(cat "$tmp/solution.log")"
  wait_phase completed 120
  read -r cpu mem < <(kubectl get pods -n $sys -o json >"$tmp/a"; kubectl get pods -n $arena -o json >"$tmp/b"
    jq -rs '[.[].items[].spec.containers[].resources.limits] |
      def cpu: if endswith("m") then rtrimstr("m")|tonumber else tonumber*1000 end;
      def mem: if endswith("Gi") then rtrimstr("Gi")|tonumber*1024 else rtrimstr("Mi")|tonumber end;
      "\(map(.cpu|cpu)|add) \(map(.memory|mem)|add)"' "$tmp/a" "$tmp/b")
  [ "$cpu" -le 2000 ] && [ "$mem" -le 2048 ] || fail "$id: limits add up to ${cpu}m and ${mem}Mi"
  echo "$cpu $mem" >>"$tmp/heavy"
  api -X POST "$base/api/mission/stop"
  wait_phase idle 90
  left=$(kubectl -n $arena get pods,deployments,replicasets,statefulsets,jobs,cronjobs,services,configmaps,secrets,persistentvolumeclaims,serviceaccounts,horizontalpodautoscalers,poddisruptionbudgets,networkpolicies,roles,rolebindings -o name |
    grep -Ev '/(kube-root-ca.crt|default|kubesouls-(base|ingress|internal|server|player|dev|platform|guest))$' || true)
  [ -z "$left" ] || fail "$name: the arena still has $left"
  ok "$name: broken, solved, clean ($(($(date +%s) - begin))s)"
}
failed=0
for id in $missions; do
  (play "$id") && continue
  failed=1 # go on: one run then shows all the failures
  api -X POST "$base/api/mission/stop" || true
  wait_phase idle 90
done
read -r heavy_cpu heavy_mem < <(awk '{ if ($1 > c) c = $1; if ($2 > m) m = $2 } END { print c + 0, m + 0 }' "$tmp/heavy")
ok "limits of the heaviest mission, server and toolbox included: ${heavy_cpu}m and ${heavy_mem}Mi"

# One shard is enough for the rest.
if [ "$part" != 1 ] || [ -n "${ONLY:-}" ]; then
  echo "done  shard ${SHARD:-1/1} of the missions"
  exit $failed
fi

# The shop: the campaign so far pays for the first upgrade, and only once.
if ! state | jq -e '.profile.upgrades | index("alias-pack")' >/dev/null; then
  api -X POST "$base/api/shop/alias-pack/buy"
fi
api -X POST "$base/api/shop/alias-pack/buy" 2>/dev/null && fail "the same upgrade was sold twice"
in_toolbox env KUBESOULS_ALIAS_PACK=1 HOME=/tmp bash --rcfile /etc/kubesouls/bashrc -ic 'type k && k get pods && type __start_kubectl >/dev/null' >/dev/null 2>&1 || fail "the Alias Pack does not work"
ok "the shop sells the Alias Pack once, and it works"

# The packs: every mission above ended with three stars.
packs=$(state | jq .profile.packs)
[ "$packs" -gt 0 ] || fail "no pack after missions with three stars"
[ "$(api -X POST "$base/api/packs/open" | jq 'length == 3 and .[0].new')" = true ] || fail "the pack has nothing new"
state | jq -e --argjson n "$packs" '.profile.packs == $n - 1 and (.profile.collection | length > 0)' >/dev/null || fail "the cards were not saved"
ok "three stars give a pack, and its cards are saved"

# Saves survive a restart of the server.
before=$(state | jq -cS .profile)
kubectl -n $sys rollout restart deployment/kubesouls >/dev/null
kubectl -n $sys rollout status deployment/kubesouls --timeout=120s >/dev/null
forward
[ "$(state | jq -cS .profile)" = "$before" ] || fail "the profile changed after a restart"
ok "progress survives a restart of the server pod: $before"
exit $failed
