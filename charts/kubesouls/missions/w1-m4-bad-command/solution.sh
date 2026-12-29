#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl get pod night-train -o yaml | sed 's/^    - srve$/    - serve/' >/tmp/train.yaml
kubectl replace --force -f /tmp/train.yaml
