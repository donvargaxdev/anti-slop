package project

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/rules/clockpoll"
	"github.com/donvargaxdev/anti-slop/internal/rules/comments"
	"github.com/donvargaxdev/anti-slop/internal/rules/conditions"
	"github.com/donvargaxdev/anti-slop/internal/rules/funclen"
	"github.com/donvargaxdev/anti-slop/internal/rules/recursion"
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

//go:embed templates/gitignore
var projectIgnore []byte

const lockHeader = "lockfile_version = 3\n"

// defaultBinary is where the generated .custom-gcl.yml has golangci-lint build the
// custom binary. A project's own .custom-gcl.yml may name another place.
const defaultBinary = "./.anti-slop/custom-gcl"

// goRunner is the reviewdog runner for the Go checks, running the binary at
// defaultBinary.
var goRunner = goRunnerFor(defaultBinary)

// goRunnerFor is the reviewdog runner running the custom binary at binary, a
// command path already quoted for the shell. A path other than the default is
// written as a quoted YAML string, so that no character in it is YAML syntax.
func goRunnerFor(binary string) string {
	cmd := "GOWORK=off golangci-lint custom >&2 && " + binary + " run --config .golangci.yml --issues-exit-code=0 --output.text.colors=false ./..."
	if binary != defaultBinary {
		var quoted strings.Builder
		encoder := json.NewEncoder(&quoted)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(cmd)
		cmd = strings.TrimSuffix(quoted.String(), "\n")
	}
	return "  golangci-lint:\n    cmd: " + cmd + "\n    errorformat: [\"%f:%l:%c: %m\"]\n"
}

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

// valeStyles links the pinned ai-tells style into the folder of Vale's styles, beside the
// rules init writes there for the document caps.
const valeStyles = `styles=$(mise where http:ai-tells) &&
      link=.anti-slop/vale/ai-tells &&
      test -d "$styles/ai-tells" &&
      mkdir -p .anti-slop/vale &&
      { [ "$link" -ef "$styles/ai-tells" ] || { test ! -e "$link" && test ! -L "$link" && ln -s "$styles/ai-tells" "$link"; }; } &&
      `

// proseRunner leaves out the cap rules, which have a runner of their own that no diff
// filters: a finding about a whole file would otherwise show only when the change touched
// the line Vale puts it on.
const proseRunner = `  vale:
    cmd: >-
      ` + valeStyles + `vale --config=.vale.ini --no-global --no-exit --output=line --filter='.Name not matches "^Cap[0-9]"' .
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
	render(generated, stacks, lock)
	return generated, nil
}

func ConfigurationWithoutNPMLock(stacks port.Stacks) map[string][]byte {
	generated := make(files)
	lock := lockHeader
	if stacks.TypeScript {
		lock = stubNPMLock(generated)
	}
	render(generated, stacks, lock)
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

func render(generated files, stacks port.Stacks, lock string) {
	stacks.Hooks = hooksOf(stacks)
	generated[".anti-slop/.gitignore"] = projectIgnore
	if stacks.Hooks != nil {
		generated[port.HooksFile] = mergeHooks(nil, *stacks.Hooks)
	}
	contributed := contributions(stacks)
	var checkTools []tool
	for _, c := range contributed {
		checkTools = append(checkTools, c.tools...)
		maps.Copy(generated, c.files)
	}
	manifest, nativeLock := nativePins(nativeTools(stacks, checkTools))
	settings := "\n[settings]\nlockfile = true\nlocked = true\n"
	runners := "runner:\n"
	if stacks.Go {
		runners += goRunner
		addGo(generated, stacks.Layers != nil)
	}
	for _, c := range contributed {
		if c.runnerAfterGo {
			runners += c.runner
		}
	}
	if stacks.TypeScript {
		manifest += typeScriptTools
		settings += "minimum_release_age = \"7d\"\n" + npmSettings
		runners += typeScriptRunner
		generated["oxlintrc.json"] = oxlintConfig
	}
	if stacks.Prose {
		runners += proseRunner
		generated[port.ValeFile] = valeIni(contributed)
	}
	tasks := lintTask
	for _, c := range contributed {
		if !c.runnerAfterGo {
			runners += c.runner
		}
		tasks += c.tasks
	}
	generated["mise.toml"] = []byte("min_version = \"" + minimumMise + "\"\n\n[tools]\n" + manifest + settings + tasks)
	generated["mise.lock"] = []byte(lock + "\n" + nativeLock)
	generated[".reviewdog.yml"] = []byte(runners)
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

func addGo(f files, layers bool) {
	f[".golangci.yml"] = golangciConfig
	f[".custom-gcl.yml"] = customGCLConfig
	f[".anti-slop/go/go.mod"] = pluginModule
	f[".anti-slop/go/go.sum"] = pluginChecksums
	f[".anti-slop/go/plugin.go"] = plugin(layers)
	f[".anti-slop/go/LICENSE"] = pluginLicense
	f[".anti-slop/go/comments/comments.go"] = []byte(comments.Source)
	f[".anti-slop/go/clockpoll/clockpoll.go"] = []byte(clockpoll.Source)
	f[".anti-slop/go/conditions/conditions.go"] = []byte(conditions.Source)
	f[".anti-slop/go/funclen/funclen.go"] = []byte(funclen.Source)
	f[".anti-slop/go/funclen/cases.go"] = []byte(funclen.CasesSource)
	f[".anti-slop/go/recursion/recursion.go"] = []byte(recursion.Source)
	f[".anti-slop/go/unitslast/unitslast.go"] = []byte(unitslast.Source)
}

// valeIni is the prose configuration and then the sections the checks add to it. A section
// that names a file comes after the prose one, because the last section that matches a file
// sets its styles.
func valeIni(contributed []contribution) []byte {
	ini := string(valeConfig)
	for _, c := range contributed {
		ini += c.valeSections
	}
	return []byte(ini)
}
