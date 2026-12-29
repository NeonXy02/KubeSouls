#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl set env deployment/mill UPSTREAM=http://granary
