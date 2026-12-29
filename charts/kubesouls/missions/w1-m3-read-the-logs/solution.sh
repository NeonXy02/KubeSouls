#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
code=$(kubectl logs gate | sed -n 's/^the code of the day is //p')
kubectl exec gate -- /workload stamp "$code"
