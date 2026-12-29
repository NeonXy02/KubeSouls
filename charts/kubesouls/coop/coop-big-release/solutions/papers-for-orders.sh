#!/bin/sh
# Runs with the permissions of the role platform. Used by the tests only.
set -eu
ns=$(kubectl config view --minify -o jsonpath='{.contexts[0].context.namespace}')
kubectl create role config-reader --verb=get --resource=configmaps
kubectl create rolebinding orders-reads --role=config-reader --serviceaccount="$ns:orders"
