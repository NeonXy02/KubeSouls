#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch deployment crypt --type=json -p '[{"op": "replace", "path": "/spec/template/spec/volumes/0/secret/secretName", "value": "silver-key"}]'
