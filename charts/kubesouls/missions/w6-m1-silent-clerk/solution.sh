#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch role archive-reader --type=json -p '[{"op": "replace", "path": "/rules/0/verbs", "value": ["get", "list"]}]'
