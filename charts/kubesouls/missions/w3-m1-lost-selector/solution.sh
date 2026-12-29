#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch service radio -p '{"spec":{"selector":{"tier":"studio"}}}'
