#!/bin/sh
# Written by anti-slop init. Run it as mise run coverage, with the command of your scenarios
# after it when they run the built program: sh .anti-slop/coverage.sh <scenario command...>.
#
# It holds each package of a declared role to its own coverage floor, never a figure pooled
# across packages, by running go-test-coverage over .testcoverage.yml.
#  1. The unit tests run per package, so a package is credited only for what its own tests run.
#     They write a text profile, which lists every package that has statements, tested or not,
#     and the counters of the Go coverage tools (go.dev/doc/build-cover).
#  2. The main packages are built with go build -cover into SCENARIO_BIN_DIR, and the scenario
#     command runs with GOCOVERDIR set, so the lines only a scenario reaches are counted.
#  3. go tool covdata merge joins the unit counters and the scenario counters, and a statement
#     counts as run when either ran it.
# A package with no statements has nothing to hold and is skipped. The figures are
# go-test-coverage's: a package's percentage is rounded to one decimal, and it passes the
# floor of 80 from 79.95 up.
set -eu
cd -- "$(dirname -- "$0")/.."
root=$(pwd)
work=.anti-slop/coverage
floors=.anti-slop/coverage-floors.txt

if ! command -v go-test-coverage >/dev/null 2>&1; then
	echo "coverage: go-test-coverage is not on the PATH; mise install --locked provides the pinned one" >&2
	exit 2
fi

rm -rf "$work"
mkdir -p "$work/unit" "$work/scenario" "$work/bin" "$work/merged"
printf '*\n' >"$work/.gitignore"

if ! go test -count=1 -covermode=atomic -coverprofile="$work/unit.out" ./... -args -test.gocoverdir="$root/$work/unit" >"$work/test.out" 2>&1; then
	cat "$work/test.out" >&2
	echo "coverage: the tests fail, so there is no figure to hold" >&2
	exit 1
fi
[ -f "$work/unit.out" ] || printf 'mode: atomic\n' >"$work/unit.out"

if [ "$#" -gt 0 ]; then
	if go build -cover -covermode=atomic -o "$root/$work/bin" ./... >"$work/build.out" 2>&1; then
		echo "coverage: running the scenarios with the programs built in \$SCENARIO_BIN_DIR"
		GOCOVERDIR="$root/$work/scenario" SCENARIO_BIN_DIR="$root/$work/bin" "$@"
	else
		cat "$work/build.out" >&2
		echo "coverage: no main package builds, so the scenarios run nothing of the project" >&2
		exit 1
	fi
else
	echo "coverage: no scenario command was given, so only the unit tests count"
fi

inputs=""
for dir in unit scenario; do
	if [ -n "$(ls -A "$work/$dir")" ]; then
		inputs="${inputs:+$inputs,}$work/$dir"
	fi
done
printf 'mode: atomic\n' >"$work/merged.out"
if [ -n "$inputs" ]; then
	go tool covdata merge -i="$inputs" -o="$work/merged"
	go tool covdata textfmt -i="$work/merged" -o="$work/merged.out"
fi

if [ ! -s "$floors" ]; then
	echo "coverage: no roles are declared in anti-slop.yaml, so the floors only report"
	exec go-test-coverage --config .testcoverage.yml --profile "$work/unit.out,$work/merged.out"
fi

# The packages that hold statements, named as go-test-coverage names them: the directory from
# the module's root, and each file of the root directory by its own name.
module=$(go list -m)
sed '/^#/d' "$floors" >"$work/patterns.txt"
held=0
for profile in "$work/unit.out" "$work/merged.out"; do
	for file in $(sed -n 's/^\(.*\.go\):[0-9][0-9.,]* [1-9][0-9]* [0-9][0-9]*$/\1/p' "$profile" | sort -u); do
		name=${file#"$module"/}
		case $name in
		*/*) name=${name%/*} ;;
		esac
		if printf '%s\n' "$name" | grep -Eq -f "$work/patterns.txt"; then
			held=$((held + 1))
		fi
	done
done
if [ "$held" -eq 0 ]; then
	echo "coverage: no package of a declared role has statements, so there is no floor to hold"
	exit 0
fi
exec go-test-coverage --config .testcoverage.yml --profile "$work/unit.out,$work/merged.out"
