#!/bin/sh
# What the other role does after that. Used by the tests only.
set -eu
kubectl rollout restart deployment antenna
