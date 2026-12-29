#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl patch cronjob census -p '{"spec":{"jobTemplate":{"spec":{"activeDeadlineSeconds":120}}}}'
kubectl create job census-now --from=cronjob/census
