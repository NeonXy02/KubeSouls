#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch service orders --type=json -p '[{"op": "replace", "path": "/spec/ports/0/targetPort", "value": 8080}]'
