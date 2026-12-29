#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl rollout undo deployment/storefront
