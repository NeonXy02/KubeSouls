#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl create serviceaccount antenna-crew
