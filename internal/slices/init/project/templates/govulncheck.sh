#!/bin/sh
# Written by anti-slop init. Run it as mise exec -- sh .anti-slop/govulncheck.sh, or through
# the lint task, which reads what it prints on stdout.
#
# It runs the pinned govulncheck over every package and its tests, with the Go toolchain the
# toolchain directive of go.mod names, so a machine whose own Go is older or newer hides
# nothing: the standard library it judges is the one the project ships. A go.mod with no
# toolchain directive is judged with the Go on the PATH.
#
# A vulnerability the code reaches is one line on stdout, file:line:column: the advisory, the
# call and the versions, at the call that reaches it. The toolchain it ran with goes to stderr.
# Finding vulnerabilities is not a failure, only reporting is: the exit is 0 for them, and
# nonzero when the scan could not run. GOVULNDB names another vulnerability database.
set -eu
cd -- "$(dirname -- "$0")/.."

if ! command -v govulncheck >/dev/null 2>&1; then
	echo "govulncheck: it is not on the PATH; mise install --locked provides the pinned one" >&2
	exit 2
fi

# The installed binary must be the pinned module at its pinned checksum, as go.sum holds it.
tool=$(command -v govulncheck)
found=$(GOTOOLCHAIN=local go version -m "$tool" | sed -nE 's/^[[:space:]]*(mod|dep)[[:space:]]+golang.org\/x\/vuln[[:space:]]+([^[:space:]]+)[[:space:]]+([^[:space:]]+).*/\2 \3/p')
if [ "$found" != "@VERSION@ @SUM@" ]; then
	echo "govulncheck: $tool is not golang.org/x/vuln @VERSION@ @SUM@, it is: ${found:-unknown}" >&2
	exit 2
fi

toolchain=$(sed -n 's/^toolchain[[:space:]]\{1,\}\([^[:space:]]*\).*/\1/p' go.mod | head -n 1 | tr -d '\r')
case $toolchain in
'' | default) ;;
*)
	if ! printf '%s\n' "$toolchain" | grep -Eq '^go[0-9][0-9A-Za-z.+-]*$'; then
		echo "govulncheck: go.mod names the toolchain \"$toolchain\", which is not a Go toolchain" >&2
		exit 2
	fi
	GOTOOLCHAIN=$toolchain
	export GOTOOLCHAIN
	;;
esac

scan=.anti-slop/vulncheck
rm -rf "$scan"
mkdir -p "$scan"
printf '*\n' >"$scan/.gitignore"
status=0
govulncheck -db "${GOVULNDB:-https://vuln.go.dev}" -test -show version ./... >"$scan/out" 2>"$scan/err" || status=$?
case $status in
0 | 3) ;;
*)
	cat "$scan/err" "$scan/out" >&2
	echo "govulncheck: the scan did not run (exit $status), so there is nothing to report" >&2
	exit "$status"
	;;
esac
sed -n 's/^Go: /govulncheck: Go toolchain /p' "$scan/out" >&2

reported=0
id=''
summary=''
module=''
fixed=''
while IFS= read -r line; do
	case $line in
	'Vulnerability #'*)
		id=${line#*: }
		id=${id%% *}
		IFS= read -r summary || summary=''
		summary=$(printf '%s\n' "$summary" | sed -E 's/^ +//')
		;;
	*'Found in: '*) module=${line##*Found in: } ;;
	*'Fixed in: '*) fixed=${line##*Fixed in: } ;;
	*)
		trace=$(printf '%s\n' "$line" | sed -nE 's/^ +#[0-9]+: ([^ ]+:[0-9]+:[0-9]+): (.*)$/\1 \2/p')
		if [ -n "$trace" ]; then
			printf '%s: %s %s (%s; found in %s, fixed in %s)\n' "${trace%% *}" "$id" "$summary" "${trace#* }" "$module" "$fixed"
			reported=$((reported + 1))
		fi
		;;
	esac
done <"$scan/out"
if [ "$status" -eq 3 ] && [ "$reported" -eq 0 ]; then
	cat "$scan/out" >&2
	echo "govulncheck: it reported vulnerabilities this check could not place on a line" >&2
fi
exit 0
