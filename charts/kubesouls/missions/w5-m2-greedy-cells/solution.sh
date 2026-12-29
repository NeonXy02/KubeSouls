#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl set resources deployment cells --requests=cpu=25m,memory=32Mi --limits=cpu=100m,memory=64Mi
