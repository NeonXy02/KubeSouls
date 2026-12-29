#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
appears() { # waits until the boss brings this object
  for _ in $(seq 90); do kubectl get "$1" >/dev/null 2>&1 && return; sleep 1; done
  echo "$1 never came" >&2; exit 1
}
kubectl patch service bridge --type=json -p '[{"op": "replace", "path": "/spec/ports/0/targetPort", "value": "http"}]'
appears deployment/canal
kubectl set env deployment/canal UPSTREAM=http://bridge
appears deployment/lighthouse
kubectl patch deployment lighthouse -p '{"spec":{"template":{"spec":{"dnsPolicy":"ClusterFirst"}}}}'
