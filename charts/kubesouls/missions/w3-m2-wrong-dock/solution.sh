#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch service ferry --type=json -p '[{"op": "replace", "path": "/spec/ports/0/targetPort", "value": 8080}]'
