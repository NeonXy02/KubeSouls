#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch configmap guidebook -p '{"data":{"inscription":"mind the stairs"}}'
