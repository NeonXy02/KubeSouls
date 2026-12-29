#!/bin/sh
# Runs the go command in a container, so Go is not needed on the host.
set -eu
cd "$(dirname "$0")/.."
exec docker run --rm -v "$PWD:/src" -w /src/server \
  -v kubesouls-gomod:/go/pkg/mod -v kubesouls-gocache:/root/.cache/go-build \
  -e CGO_ENABLED=0 -e GOTOOLCHAIN=local \
  golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa go "$@"
