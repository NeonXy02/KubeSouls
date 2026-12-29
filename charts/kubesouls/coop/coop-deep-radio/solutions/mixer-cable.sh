#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch networkpolicy mixer-cable --type=json -p '[{"op": "replace", "path": "/spec/ingress/0/from/0/podSelector/matchLabels/app", "value": "studio"}]'
