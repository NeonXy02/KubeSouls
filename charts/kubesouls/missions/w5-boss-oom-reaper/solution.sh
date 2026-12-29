#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
appears() { # waits until the boss brings this object
  for _ in $(seq 90); do kubectl get "$1" >/dev/null 2>&1 && return; sleep 1; done
  echo "$1 never came" >&2; exit 1
}
kubectl set resources deployment granary --limits=memory=96Mi
appears deployment/watchtower
kubectl set resources deployment watchtower --requests=cpu=25m,memory=32Mi --limits=cpu=100m,memory=64Mi
kubectl patch deployment watchtower --type=json -p '[{"op": "remove", "path": "/spec/template/spec/nodeSelector"}]'
appears pdb/gate
kubectl set resources deployment gate --limits=memory=96Mi
kubectl patch pdb gate -p '{"spec":{"minAvailable":1}}'
