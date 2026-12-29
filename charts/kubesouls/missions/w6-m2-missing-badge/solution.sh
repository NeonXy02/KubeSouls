#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl create serviceaccount courier-badge
kubectl rollout restart deployment courier
