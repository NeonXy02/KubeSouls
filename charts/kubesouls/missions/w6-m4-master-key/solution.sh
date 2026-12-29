#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch deployment locksmith --type=json -p '[{"op": "remove", "path": "/spec/template/spec/hostPID"}, {"op": "remove", "path": "/spec/template/spec/containers/0/securityContext/privileged"}]'
