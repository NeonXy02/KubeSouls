#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl patch deployment orders -p '{"spec":{"template":{"metadata":{"labels":{"badge":"catalog"}}}}}'
