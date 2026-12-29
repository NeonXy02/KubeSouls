#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch networkpolicy treasury --type=json -p '[{"op": "replace", "path": "/spec/ingress/0/from/0/podSelector/matchLabels/role", "value": "toll-collector"}]'
