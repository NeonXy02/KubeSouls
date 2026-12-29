#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch service storefront -p '{"spec":{"selector":{"app":"storefront"}}}'
