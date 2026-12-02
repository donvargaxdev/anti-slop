package project

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/rules/clockpoll"
	"github.com/donvargaxdev/anti-slop/internal/rules/comments"
	"github.com/donvargaxdev/anti-slop/internal/rules/conditions"
	"github.com/donvargaxdev/anti-slop/internal/rules/funclen"
	"github.com/donvargaxdev/anti-slop/internal/rules/recursion"
	"github.com/donvargaxdev/anti-slop/internal/rules/suppressions"
	"github.com/donvargaxdev/anti-slop/internal/rules/unitslast"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

//go:embed templates/golangci.yml
var golangciConfig []byte

//go:embed templates/custom-gcl.yml
var customGCLConfig []byte

//go:embed templates/plugin.mod
var pluginModule []byte

//go:embed templates/plugin.sum
var pluginChecksums []byte

//go:embed templates/plugin.go.txt
var pluginSource string

//go:embed templates/LICENSE
var pluginLicense []byte

//go:embed templates/oxlintrc.json
var oxlintConfig []byte

//go:embed templates/vale.ini
var valeConfig []byte

//go:embed templates/lint.toml
var lintTask string

//go:embed templates/pre-commit
var preCommitHook []byte

//go:embed templates/gitignore
var projectIgnore []byte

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
	generated := make(files)
	lock := lockHeader
	if stacks.TypeScript {
		resolved, err := npmLock(ctx, generated)
		if err != nil {
			return nil, err
		}
		lock = resolved
	}
	if err := render(generated, stacks, lock); err != nil {
		return nil, err
	}
	return generated, nil
}

func ConfigurationWithoutNPMLock(stacks port.Stacks) map[string][]byte {
	generated := make(files)
	lock := lockHeader
	if stacks.TypeScript {
		lock = stubNPMLock(generated)
	}
	if err := render(generated, stacks, lock); err != nil {
		return nil
	}
	return generated
}

func stubNPMLock(generated files) string {
	var lock strings.Builder
	lock.WriteString(lockHeader)
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(make([]byte, sha512.Size))
	for _, pkg := range []struct{ name, version, directory string }{
		{"oxlint", oxlintVersion, "npm-oxlint"},
		{"@interfere/landmines", landminesVersion, "npm-interfere-landmines"},
	} {
		dir := ".mise/locks/" + pkg.directory + "/" + pkg.version
		graph := fmt.Appendf(nil, "lockfileVersion: '9.0'\npackages:\n  %q:\n    resolution:\n      integrity: %s\n",
			pkg.name+"@"+pkg.version, integrity)
		generated[dir+"/aube-lock.yaml"] = graph
		generated[dir+"/package.json"] = []byte("{}\n")
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256(graph))
		fmt.Fprintf(&lock, "\n[[tools.%q]]\nversion = %q\naube = { path = %q, digest = %q }\n",
			"npm:"+pkg.name, pkg.version, dir, digest)
	}
	return lock.String()
}

func render(generated files, stacks port.Stacks, lock string) error {
	generated[".anti-slop/pre-commit"] = preCommitHook
	generated[".anti-slop/.gitignore"] = projectIgnore
	manifest, nativeLock := nativePins(nativeTools(stacks))
	settings := "\n[settings]\nlockfile = true\nlocked = true\n"
	runners := "runner:\n"
	if stacks.Go {
		runners += goRunner
		addGo(generated, stacks.Layers)
	}
	if stacks.Layers != nil {
		runners += layerRunner
	}
	if stacks.TypeScript {
		manifest += typeScriptTools
		settings += "minimum_release_age = \"7d\"\n" + npmSettings
		runners += typeScriptRunner
		generated["oxlintrc.json"] = oxlintConfig
	}
	if stacks.Prose {
		runners += proseRunner
		generated[".vale.ini"] = valeConfig
	}
	if stacks.Vulncheck {
		runners += vulncheckRunner
		generated[vulncheckScriptFile] = vulncheckScript()
	}
	tasks := lintTask
	if stacks.Floors != nil {
		tasks += coverageTask
		if err := addFloors(generated, *stacks.Floors); err != nil {
			return err
		}
	}
	if stacks.Notices != "" {
		tasks += noticesTask(stacks.Notices)
	}
	generated["mise.toml"] = []byte("min_version = \"" + minimumMise + "\"\n\n[tools]\n" + manifest + settings + tasks)
	generated["mise.lock"] = []byte(lock + "\n" + nativeLock)
	generated[".reviewdog.yml"] = []byte(runners)
	return nil
}

// plugin is the plugin's source. A line that ends in the marker registers a rule
// only a project with import rules gets: it is kept, without the marker, when
// layers is true and left out otherwise.
func plugin(layers bool) []byte {
	const marker = " // layers"
	var out strings.Builder
	for line := range strings.Lines(pluginSource) {
		kept, marked := strings.CutSuffix(line, marker+"\n")
		switch {
		case !marked:
			out.WriteString(line)
		case layers:
			out.WriteString(kept + "\n")
		}
	}
	return []byte(out.String())
}

func addGo(f files, layers *rolesport.Layers) {
	f[".golangci.yml"] = golangciConfig
	f[".custom-gcl.yml"] = customGCLConfig
	f[".anti-slop/go/go.mod"] = pluginModule
	f[".anti-slop/go/go.sum"] = pluginChecksums
	f[".anti-slop/go/plugin.go"] = plugin(layers != nil)
	f[".anti-slop/go/LICENSE"] = pluginLicense
	f[".anti-slop/go/comments/comments.go"] = []byte(comments.Source)
	f[".anti-slop/go/clockpoll/clockpoll.go"] = []byte(clockpoll.Source)
	f[".anti-slop/go/conditions/conditions.go"] = []byte(conditions.Source)
	f[".anti-slop/go/funclen/funclen.go"] = []byte(funclen.Source)
	f[".anti-slop/go/funclen/cases.go"] = []byte(funclen.CasesSource)
	f[".anti-slop/go/recursion/recursion.go"] = []byte(recursion.Source)
	f[".anti-slop/go/unitslast/unitslast.go"] = []byte(unitslast.Source)
	if layers == nil {
		return
	}
	f[".anti-slop/go/suppressions/suppressions.go"] = []byte(suppressions.Source)
	if len(layers.Components) > 0 {
		f[port.LayerFile] = renderLayers(*layers)
	}
}

// addFloors adds the coverage floors: the check's script, the coverage tool's
// configuration as a project with none gets it, and the list of the packages the
// floors hold once a role names one.
func addFloors(f files, floors rolesport.Floors) error {
	config, err := MergeCoverageConfig(nil, floors)
	if err != nil {
		return err
	}
	f[coverageScriptFile] = coverageScript
	f[port.CoverageFile] = config
	if len(floors.Groups) > 0 {
		f[port.FloorFile] = renderFloors(floors)
	}
	return nil
}
