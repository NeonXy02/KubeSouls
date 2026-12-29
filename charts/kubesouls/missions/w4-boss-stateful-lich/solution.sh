#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
appears() { # waits until the boss brings this object
  for _ in $(seq 90); do kubectl get "$1" >/dev/null 2>&1 && return; sleep 1; done
  echo "$1 never came" >&2; exit 1
}
kubectl delete pvc soul-lich-0 --wait=false
kubectl delete pod lich-0
appears deployment/scrolls
kubectl patch deployment scrolls --type=json -p '[{"op": "replace", "path": "/spec/template/spec/volumes/0/secret/secretName", "value": "wax-seal"}]'
kubectl patch configmap library -p '{"data":{"verse":"klaatu barada nikto"}}'
appears cronjob/exorcism
kubectl get cronjob exorcism -o yaml | sed 's/- tusk$/- task/; s/activeDeadlineSeconds: 3$/activeDeadlineSeconds: 60/' | kubectl apply -f - 2>/dev/null
kubectl create job exorcism-now --from=cronjob/exorcism
