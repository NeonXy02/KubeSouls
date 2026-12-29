#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl patch configmap catalog-pages -p '{"data":{"cover":"everything must go"}}'
