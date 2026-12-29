#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch poddisruptionbudget mixer --type=json -p '[{"op": "replace", "path": "/spec/minAvailable", "value": 0}]'
