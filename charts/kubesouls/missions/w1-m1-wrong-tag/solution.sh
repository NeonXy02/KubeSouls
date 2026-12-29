#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
good=$(kubectl get pod lantern-1 -o jsonpath='{.spec.containers[0].image}')
kubectl set image pod/lantern-2 "lantern=$good"
