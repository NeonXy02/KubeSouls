#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch rolebinding chef-counts-heads --type=json -p '[{"op": "replace", "path": "/subjects/0/name", "value": "chef"}]'
