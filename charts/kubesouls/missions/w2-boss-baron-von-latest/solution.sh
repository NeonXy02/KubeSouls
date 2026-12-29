#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
appears() { # waits until the boss brings this object
  for _ in $(seq 90); do kubectl get "$1" >/dev/null 2>&1 && return; sleep 1; done
  echo "$1 never came" >&2; exit 1
}
kubectl rollout undo deployment gazette
appears deployment/parade
kubectl patch deployment parade --type=json -p '[{"op": "replace", "path": "/spec/template/spec/containers/0/readinessProbe/httpGet/port", "value": 8080}]'
kubectl scale deployment parade --replicas=2
appears deployment/decree
until kubectl rollout history deployment decree 2>/dev/null | grep -q 'release 8'; do sleep 1; done
kubectl rollout undo deployment decree
