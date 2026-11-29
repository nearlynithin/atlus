#!/bin/sh
# Wrapper around podman-compose.
#
# podman-compose 1.x does not interpolate ${VAR} from --env-file, so the
# stack env is exported into the shell before invoking compose.
set -eu
cd "$(dirname "$0")/.."
set -a
. deploy/stack.env
set +a
exec podman-compose -f deploy/compose.yaml "$@"
