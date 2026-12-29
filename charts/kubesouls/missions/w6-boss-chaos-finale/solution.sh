#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
appears() { # waits until the boss brings this object
  for _ in $(seq 90); do kubectl get "$1" >/dev/null 2>&1 && return; sleep 1; done
  echo "$1 never came" >&2; exit 1
}
kubectl rollout undo deployment core
kubectl patch service core --type=json -p '[{"op": "replace", "path": "/spec/ports/0/targetPort", "value": 8080}]'
appears deployment/relay
kubectl patch configmap routes -p '{"data":{"next":"http://core"}}'
kubectl rollout restart deployment relay
appears deployment/console
kubectl set resources deployment console --limits=memory=96Mi
appears deployment/citadel
kubectl create serviceaccount gatekeeper
kubectl patch deployment citadel --type=json -p '[{"op": "remove", "path": "/spec/template/spec/containers/0/securityContext/privileged"}]'
