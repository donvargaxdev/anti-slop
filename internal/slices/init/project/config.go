package project

import (
	"context"
	"embed"

	"github.com/donvargaxdev/anti-slop/internal/rules/comments"
	"github.com/donvargaxdev/anti-slop/internal/rules/conditions"
	"github.com/donvargaxdev/anti-slop/internal/rules/funclen"
	"github.com/donvargaxdev/anti-slop/internal/rules/recursion"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

//go:embed templates/*
var templates embed.FS

const lockHeader = "lockfile_version = 3\n"
const goRunner = `  golangci-lint:
    cmd: GOWORK=off golangci-lint custom >&2 && ./.anti-slop/custom-gcl run --config .golangci.yml --issues-exit-code=0 --output.text.colors=false ./...
    errorformat: ["%f:%l:%c: %m"]
`
const typeScriptRunner = `  oxlint:
    cmd: >-
      prefix=$(mise where npm:@interfere/landmines) &&
      plugin="$prefix/node_modules/@interfere/landmines" &&
      link=.anti-slop/landmines &&
      test -d "$plugin" &&
      { [ "$link" -ef "$plugin" ] || { test ! -e "$link" && test ! -L "$link" && ln -s "$plugin" "$link"; }; } &&
      oxlint --config oxlintrc.json --format checkstyle .
    format: checkstyle
`
const proseRunner = `  vale:
    cmd: >-
      styles=$(mise where http:ai-tells) &&
      link=.anti-slop/styles &&
      test -d "$styles/ai-tells" &&
      { [ "$link" -ef "$styles" ] || { test ! -e "$link" && test ! -L "$link" && ln -s "$styles" "$link"; }; } &&
      vale --config=.vale.ini --no-global --no-exit --output=line .
    errorformat: ["%f:%l:%c:%m"]
`

type files map[string][]byte

func configuration(ctx context.Context, stacks port.Stacks) (files, error) {
	generated := files{}
	manifest, nativeLock := nativePins(nativeTools(stacks))
	settings := "\n[settings]\nlockfile = true\nlocked = true\n"
	lock := lockHeader
	runners := "runner:\n"
	if stacks.Go {
		runners += goRunner
		if err := addGo(generated); err != nil {
			return nil, err
		}
	}
	if stacks.TypeScript {
		manifest += typeScriptTools
		settings += "minimum_release_age = \"7d\"\n" + npmSettings
		runners += typeScriptRunner
		if err := generated.add("oxlintrc.json", "oxlintrc.json"); err != nil {
			return nil, err
		}
		resolved, err := npmLock(ctx, generated)
		if err != nil {
			return nil, err
		}
		lock = resolved
	}
	if stacks.Prose {
		runners += proseRunner
		if err := generated.add(".vale.ini", "vale.ini"); err != nil {
			return nil, err
		}
	}
	task, err := templates.ReadFile("templates/lint.toml")
	if err != nil {
		return nil, err
	}
	generated["mise.toml"] = []byte("min_version = \"" + minimumMise + "\"\n\n[tools]\n" + manifest + settings + string(task))
	generated["mise.lock"] = []byte(lock + "\n" + nativeLock)
	generated[".reviewdog.yml"] = []byte(runners)
	for target, template := range map[string]string{
		".anti-slop/pre-commit": "pre-commit",
		".anti-slop/.gitignore": "gitignore",
	} {
		if err := generated.add(target, template); err != nil {
			return nil, err
		}
	}
	return generated, nil
}

func (f files) add(target, template string) error {
	data, err := templates.ReadFile("templates/" + template)
	if err != nil {
		return err
	}
	f[target] = data
	return nil
}

func addGo(f files) error {
	for target, template := range map[string]string{
		".golangci.yml":           "golangci.yml",
		".custom-gcl.yml":         "custom-gcl.yml",
		".anti-slop/go/go.mod":    "plugin.mod",
		".anti-slop/go/go.sum":    "plugin.sum",
		".anti-slop/go/plugin.go": "plugin.go.txt",
		".anti-slop/go/LICENSE":   "LICENSE",
	} {
		if err := f.add(target, template); err != nil {
			return err
		}
	}
	f[".anti-slop/go/comments/comments.go"] = []byte(comments.Source)
	f[".anti-slop/go/conditions/conditions.go"] = []byte(conditions.Source)
	f[".anti-slop/go/funclen/funclen.go"] = []byte(funclen.Source)
	f[".anti-slop/go/funclen/cases.go"] = []byte(funclen.CasesSource)
	f[".anti-slop/go/recursion/recursion.go"] = []byte(recursion.Source)
	return nil
}
