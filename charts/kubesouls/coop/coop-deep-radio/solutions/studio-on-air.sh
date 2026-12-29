#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl patch deployment studio --type=json -p '[{"op": "replace", "path": "/spec/template/spec/containers/0/args", "value": ["serve"]}]'
