#!/bin/sh
# Runs with the permissions of the role dev. Used by the tests only.
set -eu
kubectl patch cronjob prep --type=json -p '[{"op": "replace", "path": "/spec/jobTemplate/spec/template/spec/containers/0/args", "value": ["task"]}]'
kubectl create job prep-now --from=cronjob/prep
