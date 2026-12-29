#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
head() { # waits until the boss grows this head
  for _ in $(seq 60); do kubectl get pod "$1" >/dev/null 2>&1 && return; sleep 1; done
  echo "$1 never grew" >&2; exit 1
}
bad=$(kubectl get pod hydra-1 -o jsonpath='{.spec.containers[0].image}')
good=${bad%-lates}
kubectl set image pod/hydra-1 "app=$good"
head hydra-2
kubectl set image pod/hydra-2 "app=$good"
kubectl label pod hydra-2 head=two --overwrite
head hydra-3
kubectl get pod hydra-3 -o yaml | sed "s/^    - srve\$/    - serve/; s|^    image: .*|    image: $good|" >/tmp/head.yaml
kubectl replace --force -f /tmp/head.yaml
