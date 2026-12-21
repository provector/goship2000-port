#!/bin/sh
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
exec "$here/../run-visibility.sh" --theatre GULF --time night --visibility Excellent "$@"
