#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch deployment emperor --type=json -p '[{"op": "replace", "path": "/spec/template/spec/securityContext/runAsUser", "value": 65532}]'
