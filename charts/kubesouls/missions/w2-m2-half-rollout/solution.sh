#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl rollout undo deployment tram
