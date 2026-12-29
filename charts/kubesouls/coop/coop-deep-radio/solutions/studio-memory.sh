#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl set resources deployment studio --limits=cpu=100m,memory=64Mi
