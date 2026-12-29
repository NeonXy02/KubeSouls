#!/bin/sh
# Runs inside the toolbox, with the player's permissions. Used by the CI only.
set -eu
kubectl get statefulset tomb -o yaml | sed '/storageClassName/d' >/tmp/tomb.yaml
kubectl delete statefulset tomb
kubectl delete pvc relics-tomb-0
kubectl replace --force -f /tmp/tomb.yaml
