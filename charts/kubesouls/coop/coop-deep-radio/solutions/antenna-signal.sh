#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch service antenna --type=json -p '[{"op": "remove", "path": "/spec/selector/signal"}]'
