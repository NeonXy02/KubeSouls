#!/usr/bin/env bash
# Opens the game on this computer, like "make play", and the co-op port to the
# local network, so that a friend can join. Leave it running; Ctrl-C closes
# both. Only port COOP_PORT is open to the network: it asks for an account, and
# without a room it sends everyone away.
#
#	CLUSTER=name  RELEASE=kubesouls  PORT=8080  COOP_PORT=8443
set -uo pipefail
cd "$(dirname "$0")/.."
cluster=${CLUSTER:-kubesouls} port=${PORT:-8080} coop=${COOP_PORT:-8443} sys=${RELEASE:-kubesouls}-system
export KUBECONFIG="$PWD/.kubeconfig"
[ "$cluster" = kubesouls ] || KUBECONFIG="$KUBECONFIG-$cluster"
tmp=$(mktemp -d)
pids=()
cleanup() {
  trap - EXIT INT TERM
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null; done
  wait 2>/dev/null
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 0' INT TERM

token=$(kubectl -n $sys get secret kubesouls-token -o jsonpath='{.data.token}' | base64 -d) && [ -n "$token" ] ||
  { echo "The game is not installed on the cluster $cluster: run \"make up\" first."; exit 1; }
for p in "$port" "$coop"; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
    echo "Port $p is taken. If \"make play\" is running, stop it: this command does its job too."
    exit 1
  fi
done

# The address of this computer on the network of the default route.
lan() {
  if command -v ipconfig >/dev/null && command -v route >/dev/null; then
    ipconfig getifaddr "$(route -n get default 2>/dev/null | awk '/interface:/ { print $2 }')" 2>/dev/null
  else
    ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p'
  fi
}
# A forward ends when the server restarts: this one starts again.
forward() { # address, ports
  local child=
  trap 'kill "$child" 2>/dev/null; exit 0' TERM
  while :; do
    kubectl -n $sys port-forward --address "$1" service/kubesouls "$2" >/dev/null 2>"$tmp/${2%%:*}" & child=$!
    wait "$child"
    sleep 1
  done
}
forward 127.0.0.1 "$port:80" & pids+=($!)
forward 0.0.0.0 "$coop:8443" & pids+=($!)

# Tells the page that the port is open, and at which address.
base=http://localhost:$port
say() { curl -fs --max-time 4 -b "$tmp/jar" -c "$tmp/jar" -H "Origin: $base" --data-binary @- "$base/api/$1" >/dev/null 2>&1; }
shown=
while :; do
  address=$(lan)
  [ "$coop" = 8443 ] || [ -z "$address" ] || address=$address:$coop
  if [ "$address" != "$shown" ]; then
    shown=$address
    echo
    echo "  Play here:            $base"
    echo "  Your friend types:    ${address:-no network found, are you connected?}"
    echo
    echo "  Leave this running. Ctrl-C closes the door."
  fi
  if curl -kfs --max-time 4 "https://127.0.0.1:$coop/coop/v1/hello" >/dev/null 2>&1; then
    body="{\"address\":\"$address\"}"
    printf '%s' "$body" | say coop/forward || {
      printf '{"token":"%s"}' "$token" | say login
      printf '%s' "$body" | say coop/forward
    }
  fi
  sleep 4 & wait $!
done
