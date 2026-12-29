#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl patch deployment kitchen --type=json -p '[{"op": "remove", "path": "/spec/template/spec/nodeSelector"}]'
