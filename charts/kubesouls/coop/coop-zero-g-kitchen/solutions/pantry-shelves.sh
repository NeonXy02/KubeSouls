#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl set env deployment/pantry PORT-
