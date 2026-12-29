#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch pdb wardens -p '{"spec":{"minAvailable":1}}'
