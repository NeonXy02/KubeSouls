#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
kubectl patch service waiter -p '{"spec":{"selector":{"app":"waiter"}}}'
