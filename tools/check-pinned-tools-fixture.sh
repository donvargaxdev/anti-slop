#!/bin/sh
set -eu

test "$#" -eq 1 || { echo "usage: $0 <generated project>" >&2; exit 2; }
dir=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
exec python3 "$dir/check-pinned-tools-fixture.py" "$1"
