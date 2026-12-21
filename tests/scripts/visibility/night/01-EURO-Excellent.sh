#!/bin/sh
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
exec "$here/../run-visibility.sh" --theatre EURO --time night --visibility Excellent "$@"
