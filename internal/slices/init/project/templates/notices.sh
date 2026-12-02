#!/bin/sh
# Written by anti-slop init. Run it as mise run notices, or mise exec -- sh .anti-slop/notices.sh.
#
# It asks the pinned go-licenses to save the licence and notice files of every dependency the
# module builds, and puts them in one file between two marker lines. The licence texts are
# go-licenses' own, copied as the upstream ships them. The module itself is left out, and so is
# every line of the file outside the markers: attribution a person wrote stays where it is. A
# file without markers keeps all it holds and gets the block after it, and a second run writes
# the same block. NOTICES_FILE names another file than THIRD_PARTY_NOTICES.md.
set -eu
cd -- "$(dirname -- "$0")/.."

begin='<!-- anti-slop notices: begin. Written by anti-slop init; edit outside these markers. -->'
end='<!-- anti-slop notices: end -->'
out=${NOTICES_FILE:-THIRD_PARTY_NOTICES.md}

if ! command -v go-licenses >/dev/null 2>&1; then
	echo "notices: go-licenses is not on the PATH; mise install --locked provides the pinned one" >&2
	exit 2
fi

# The installed binary must be the pinned module at its pinned checksum, as go.sum holds it.
tool=$(command -v go-licenses)
found=$(GOTOOLCHAIN=local go version -m "$tool" | sed -nE 's/^[[:space:]]*(mod|dep)[[:space:]]+github.com\/google\/go-licenses\/v2[[:space:]]+([^[:space:]]+)[[:space:]]+([^[:space:]]+).*/\2 \3/p')
if [ "$found" != "@VERSION@ @SUM@" ]; then
	echo "notices: $tool is not github.com/google/go-licenses/v2 @VERSION@ @SUM@, it is: ${found:-unknown}" >&2
	exit 2
fi

module=$(sed -n 's/^module[[:space:]]\{1,\}\([^[:space:]]*\).*/\1/p' go.mod | head -n 1 | tr -d '"`\r')
if [ -z "$module" ]; then
	echo "notices: go.mod names no module" >&2
	exit 2
fi

if [ -L "$out" ] || { [ -e "$out" ] && [ ! -f "$out" ]; }; then
	echo "notices: $out is not a regular file" >&2
	exit 2
fi
if [ -f "$out" ]; then
	opening=$(grep -cxF -- "$begin" "$out" || true)
	closing=$(grep -cxF -- "$end" "$out" || true)
	if [ "$opening" -ne "$closing" ] || [ "$opening" -gt 1 ]; then
		echo "notices: $out holds $opening opening and $closing closing markers, so it is not changed" >&2
		exit 2
	fi
	if [ "$opening" -eq 1 ] && [ "$(grep -nxF -- "$begin" "$out" | sed 's/:.*//')" -gt "$(grep -nxF -- "$end" "$out" | sed 's/:.*//')" ]; then
		echo "notices: the closing marker of $out comes before the opening one, so it is not changed" >&2
		exit 2
	fi
else
	opening=0
fi

work=.anti-slop/notices
rm -rf "$work"
mkdir -p "$work"
printf '*\n' >"$work/.gitignore"

if ! go mod download >"$work/download.out" 2>&1; then
	cat "$work/download.out" >&2
	echo "notices: the dependencies could not be downloaded, so there is nothing to write" >&2
	exit 1
fi
if ! go-licenses save ./... --ignore "$module" --save_path "$work/saved" --force >"$work/save.out" 2>&1; then
	cat "$work/save.out" >&2
	echo "notices: go-licenses could not save the licences, so $out is not changed" >&2
	exit 1
fi

block="$work/block"
{
	printf '%s\n' "$begin"
	if [ -d "$work/saved" ]; then
		(cd "$work/saved" && find . -type f | LC_ALL=C sort) | while IFS= read -r file; do
			file=${file#./}
			printf '\n## %s\n\n### %s\n\n~~~~text\n' "${file%/*}" "${file##*/}"
			cat -- "$work/saved/$file"
			printf '\n~~~~\n'
		done
	fi
	printf '%s\n' "$end"
} >"$block"

result="$work/result"
if [ "$opening" -eq 1 ]; then
	before=$(($(grep -nxF -- "$begin" "$out" | sed 's/:.*//') - 1))
	after=$(($(grep -nxF -- "$end" "$out" | sed 's/:.*//') + 1))
	{
		head -n "$before" "$out"
		cat "$block"
		tail -n +"$after" "$out"
	} >"$result"
elif [ -f "$out" ]; then
	{
		cat "$out"
		if [ -s "$out" ]; then
			if [ "$(tail -c 1 "$out" | wc -l)" -eq 0 ]; then
				printf '\n'
			fi
			printf '\n'
		fi
		cat "$block"
	} >"$result"
else
	cp "$block" "$result"
fi
cat "$result" >"$out"
echo "notices: $out holds the licences of the dependencies of $module"
