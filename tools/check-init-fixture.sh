#!/bin/sh
set -eu

root=$(CDPATH="" cd -- "$(dirname -- "$0")/.." && pwd)
mode=${1:-go}
if [ "$mode" = interrupt ]; then
	cd "$root"
	exec go test ./features -count=1 -run '^TestInitializeInterruptsToolResolution$'
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd "$root" && go build -o "$tmp/anti-slop" ./cmd/anti-slop)

init() {
	"$tmp/anti-slop" init || {
		code=$?
		echo "expected init to succeed in the fixture; exit $code" >&2
		exit "$code"
	}
}

case "$mode" in
go)
	git init -q --bare -b main "$tmp/origin.git"
	git init -q -b main "$tmp/project"
	cd "$tmp/project"
	git config user.name Fixture
	git config user.email fixture@example.invalid
	git remote add origin "$tmp/origin.git"
	go mod init example.invalid/fixture
	cat > calls_test.go <<'GO'
package fixture

import "time"

func oldHelper() {
	time.Sleep(1)
}
GO
	git add go.mod calls_test.go
	git -c commit.gpgsign=false commit -qm base
	git push -qu origin main
	git remote set-head origin main
	git switch -qc change
	cat >> calls_test.go <<'GO'

func changedHelper() {
	time.Sleep(2)
}
GO
	git add calls_test.go
	git -c commit.gpgsign=false commit -qm change
	init
	test -s .custom-gcl.yml
	test -s .anti-slop/go/go.mod
	test ! -e oxlintrc.json
	test ! -e .vale.ini
	mise generate git-pre-commit --task=lint > "$tmp/generated-hook"
	sed '/^$/d' "$tmp/generated-hook" > "$tmp/hook"
	cmp .anti-slop/pre-commit "$tmp/hook"
	mise trust "$PWD/mise.toml"
	mise install --locked
	MISE_COLOR=0 mise run lint > "$tmp/report" 2>&1 || {
		cat "$tmp/report"
		exit 1
	}
	cat "$tmp/report"
	old=$(grep -nF "time.Sleep(1)" calls_test.go | cut -d: -f1)
	new=$(grep -nF "time.Sleep(2)" calls_test.go | cut -d: -f1)
	grep -Eq "calls_test[.]go:${new}(:|[[:space:]])" "$tmp/report"
	if grep -Eq "calls_test[.]go:${old}(:|[[:space:]])" "$tmp/report"; then exit 1; fi
	;;
typescript)
	git init -q -b main "$tmp/project"
	cd "$tmp/project"
	printf "%s\n" "{}" > package.json
	printf "%s\n" "{}" > tsconfig.json
	printf "%s\n" "export const value = 1" > index.ts
	init
	test -s oxlintrc.json
	test ! -e .golangci.yml
	test ! -e .vale.ini
	sh "$root/tools/check-pinned-tools-fixture.sh" "$PWD"
	;;
mixed)
	mkdir -p "$tmp/mixed/src" "$tmp/mixed/pkg" "$tmp/mixed/docs" "$tmp/unsupported"
	cd "$tmp/mixed"
	printf "package fixture\n" > src/only_test.go
	printf "export {}\n" > pkg/VIEW.TSX
	printf "Guide\n" > docs/Guide.markdown
	init
	test -s .golangci.yml
	test -s oxlintrc.json
	test -s .vale.ini
	cd "$tmp/unsupported"
	touch Makefile main.js
	code=0
	"$tmp/anti-slop" init >out 2>err || code=$?
	test "$code" -eq 82
	grep -Fq "no Go, TypeScript or prose files" err
	test ! -e mise.toml
	;;
prose)
	mkdir "$tmp/project"
	cd "$tmp/project"
	printf "Guide\n" > Guide.MARKDOWN
	init
	test -s .vale.ini
	test ! -e oxlintrc.json
	test ! -e .golangci.yml
	grep -Fq 'BasedOnStyles = ai-tells' .vale.ini
	grep -Fq 'http:ai-tells' mise.lock
	grep -Fq 'vale --config=.vale.ini' .reviewdog.yml
	;;
*) echo "usage: $0 [go|typescript|mixed|prose|interrupt]" >&2; exit 2 ;;
esac
