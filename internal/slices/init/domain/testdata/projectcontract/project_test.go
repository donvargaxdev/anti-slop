package projectcontract

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	rolesconfig "github.com/donvargaxdev/anti-slop/internal/engine/roles/config"
	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/command"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/domain"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/project"
)

func TestInitializePropagatesCancelledTraversal(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	p := &porttest.Project{Files: map[string][]byte{"fixture.go": nil}, Render: project.ConfigurationWithoutNPMLock}
	assertCancelled(t, domain.Initialize(ctx, p))
	if p.Stacks != (port.Stacks{}) {
		t.Errorf("cancelled initialization configured %+v", p.Stacks)
	}
}

type cancellingProject struct {
	porttest.Project
	cancel context.CancelFunc
}

func (p *cancellingProject) Visit(ctx context.Context, visit func(string) bool) port.Failure {
	failure := p.Project.Visit(ctx, visit)
	p.cancel()
	return failure
}

func TestInitializeStopsAfterTraversal(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := &cancellingProject{
		Project: porttest.Project{
			Files: map[string][]byte{"Makefile": nil}, Render: project.ConfigurationWithoutNPMLock,
		},
		cancel: cancel,
	}
	assertCancelled(t, domain.Initialize(ctx, p))
	if p.Stacks != (port.Stacks{}) {
		t.Errorf("cancelled initialization configured %+v", p.Stacks)
	}
}

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) {
	return 0, fs.ErrClosed
}

func TestInitReportsOutputFailure(t *testing.T) {
	var stderr strings.Builder
	ui := &cli.UI{Stdout: closedOutput{}, Stderr: &stderr, Classifiers: []cli.Classifier{command.Classify}}
	p := &porttest.Project{Files: map[string][]byte{"fixture.go": nil}, Render: project.ConfigurationWithoutNPMLock}
	if code := (command.CLI{}).Run(t.Context(), ui, p); code != 100 || stderr.Len() == 0 {
		t.Errorf("expected an internal output error, got %d with stderr %q", code, stderr.String())
	}
}

func TestInitClassifiesUnexpectedFailureAsInternal(t *testing.T) {
	ui := &cli.UI{Stdout: io.Discard, Stderr: io.Discard, Classifiers: []cli.Classifier{command.Classify}}
	if code := ui.Fail(&port.Failed{Detail: "unexpected failure type"}, false); code != 100 {
		t.Errorf("unexpected failure type returned %d, want 100", code)
	}
}

type fixture struct {
	port.Project
	snapshot func() projectState
}

type projectState struct {
	files      map[string]string
	configured bool
}

func TestProjectContract(t *testing.T) {
	for name, open := range map[string]func(*testing.T, map[string][]byte) fixture{
		"disk": diskFixture,
		"fake": fakeFixture,
	} {
		t.Run(name, func(t *testing.T) {
			t.Run("traversal", func(t *testing.T) { checkTraversal(t, open) })
			t.Run("cancellation", func(t *testing.T) { checkCancellation(t, open) })
			t.Run("go.mod", func(t *testing.T) { checkGoMod(t, open) })
			t.Run("packages", func(t *testing.T) { checkPackages(t, open) })
			t.Run("manifests", func(t *testing.T) { checkManifests(t, open) })
			t.Run("idempotence", func(t *testing.T) { checkIdempotence(t, open) })
			t.Run("conflict", func(t *testing.T) { checkConflict(t, open) })
			t.Run("lock conflict", func(t *testing.T) { checkLockConflict(t, open) })
			t.Run("Go config conflict", func(t *testing.T) { checkGoConfigConflict(t, open) })
			t.Run("unselected Go config", func(t *testing.T) { checkUnselectedGoConfig(t, open) })
			t.Run("blocked npm lock directory", func(t *testing.T) { checkBlockedNPMLockDirectory(t, open) })
			t.Run("blocked npm sidecar directory", func(t *testing.T) { checkBlockedNPMSidecarDirectory(t, open) })
			t.Run("blocked reuse lock directory", func(t *testing.T) { checkBlockedReuseLockDirectory(t, open) })
			t.Run("import policy follows the roles", func(t *testing.T) { checkPolicyFollowsRoles(t, open) })
			t.Run("import policy without a go.mod", func(t *testing.T) { checkPolicyOfAProjectWithoutAGoMod(t, open) })
			t.Run("import policy of someone else's", func(t *testing.T) { checkForeignPolicy(t, open) })
			t.Run("coverage task follows the go.mod", func(t *testing.T) { checkCoverageFollowsTheGoMod(t, open) })
			t.Run("vulnerability check follows the go.mod", func(t *testing.T) { checkVulncheckFollowsTheGoMod(t, open) })
			t.Run("floors merge into the project's file", func(t *testing.T) { checkFloorsMergeIntoTheProjectsFile(t, open) })
			t.Run("floors follow the go.mod", func(t *testing.T) { checkFloorsFollowTheGoMod(t, open) })
			t.Run("floors drop with the roles", func(t *testing.T) { checkFloorsDropWithTheRoles(t, open) })
			t.Run("a file with init's header is replaced", func(t *testing.T) { checkHeaderedFilesAreReplaced(t, open) })
			t.Run("a file with no header is refused", func(t *testing.T) { checkHeaderlessFilesAreRefused(t, open) })
			t.Run("a starter is written once and then the project's", func(t *testing.T) { checkStarterIsTheProjects(t, open) })
			t.Run("files that hold no comment follow go.mod", func(t *testing.T) { checkCompanionsFollowTheirHeader(t, open) })
		})
	}
}

func TestProjectContractMergesMise(t *testing.T) {
	for name, open := range map[string]func(*testing.T, map[string][]byte) fixture{
		"disk": diskFixture,
		"fake": fakeMiseFixture,
	} {
		t.Run(name, func(t *testing.T) {
			t.Run("the project's own entries", func(t *testing.T) { checkMiseMergesTheProjectsEntries(t, open) })
			t.Run("what init no longer writes", func(t *testing.T) { checkMiseDropsWhatInitNoLongerWrites(t, open) })
			t.Run("an entry whose marker is gone", func(t *testing.T) { checkMiseKeepsAnEntryWithoutItsMarker(t, open) })
			t.Run("what is not TOML", func(t *testing.T) { checkMiseRefusesWhatIsNotTOML(t, open) })
			t.Run("values of every shape", func(t *testing.T) { checkMiseKeepsValuesOfEveryShape(t, open) })
			t.Run("a string that ends in a quote", func(t *testing.T) { checkMiseReadsAStringThatEndsInAQuote(t, open) })
			t.Run("a key that would be a table and a string", func(t *testing.T) { checkMiseRefusesATableAndAString(t, open) })
			t.Run("a directory in place of a file", func(t *testing.T) { checkMiseRefusesADirectory(t, open) })
		})
	}
}

func TestProjectContractSharedConfiguration(t *testing.T) {
	disk := diskFixture(t, map[string][]byte{"fixture.go": nil})
	if err := disk.Configure(t.Context(), port.Stacks{Go: true}); err != nil {
		t.Fatal(err)
	}
	want := disk.snapshot()
	manifest := want.files["mise.toml"]
	for name, open := range map[string]func(*testing.T, map[string][]byte) fixture{
		"disk": diskFixture,
		"fake": fakeFixture,
	} {
		t.Run(name, func(t *testing.T) {
			t.Run("existing identical manifest", func(t *testing.T) {
				p := open(t, map[string][]byte{"fixture.go": nil, "mise.toml": []byte(manifest)})
				if err := p.Configure(t.Context(), port.Stacks{Go: true}); err != nil {
					t.Fatalf("configuring with identical mise.toml: %v", err)
				}
				assertSnapshot(t, p, want)
			})
			t.Run("owned reviewdog config", func(t *testing.T) {
				checkOwnedConfiguration(t, open, ".reviewdog.yml", "runner: {}\n",
					"fixture.go", port.Stacks{Go: true})
			})
			t.Run("owned Vale config", func(t *testing.T) {
				checkOwnedConfiguration(t, open, ".vale.ini", "MinAlertLevel = error\n",
					"README.md", port.Stacks{Prose: true})
			})
			t.Run("owned npm sidecar", func(t *testing.T) {
				checkOwnedConfiguration(t, open, ".mise/locks/npm-oxlint/1.92.0/aube-lock.yaml", "packages: {}\n",
					"index.ts", port.Stacks{TypeScript: true})
			})
			t.Run("owned npm sidecar with empty versioned graph", func(t *testing.T) {
				checkOwnedConfiguration(t, open, ".mise/locks/npm-oxlint/1.92.0/aube-lock.yaml",
					"lockfileVersion: '9.0'\npackages: {}\n", "index.ts", port.Stacks{TypeScript: true})
			})
			t.Run("blocked configuration directory", func(t *testing.T) {
				p := open(t, map[string][]byte{"fixture.go": nil, ".anti-slop/go": []byte("owned\n")})
				before := p.snapshot()
				failure := p.Configure(t.Context(), port.Stacks{Go: true})
				assertConfigurationFailure(t, failure, ".anti-slop/go must be a project directory")
				assertSnapshot(t, p, before)
			})
			t.Run("configuration path is a directory", func(t *testing.T) {
				p := open(t, map[string][]byte{"fixture.go": nil, ".reviewdog.yml/owned.txt": nil})
				before := p.snapshot()
				failure := p.Configure(t.Context(), port.Stacks{Go: true})
				assertConfigurationFailure(t, failure, ".reviewdog.yml already exists")
				assertSnapshot(t, p, before)
			})
		})
	}
}

func TestProjectContractMergesGoLockIntoMixedProject(t *testing.T) {
	goOnly := diskFixture(t, map[string][]byte{"fixture.go": nil})
	if failure := domain.Initialize(t.Context(), goOnly); failure != nil {
		t.Fatal(failure)
	}
	goLock := goOnly.snapshot().files["mise.lock"]
	if goLock == "" {
		t.Fatal("Go initialization did not generate mise.lock")
	}

	for name, open := range map[string]func(*testing.T, map[string][]byte) fixture{
		"disk": diskFixture,
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t, map[string][]byte{
				"fixture.go": nil,
				"index.ts":   nil,
				"mise.lock":  []byte(goLock),
			})
			if failure := domain.Initialize(t.Context(), p); failure != nil {
				t.Fatal(failure)
			}
			got := p.snapshot().files["mise.lock"]
			for _, want := range []string{"[[tools.\"github:golangci/golangci-lint\"]]", "[[tools.\"npm:oxlint\"]]"} {
				if !strings.Contains(got, want) {
					t.Errorf("the merged lock lacks %s:\n%s", want, got)
				}
			}
		})
	}
}

func TestProjectContractExistingNPMSidecar(t *testing.T) {
	const name = ".mise/locks/npm-oxlint/1.92.0/aube-lock.yaml"
	stacks := port.Stacks{TypeScript: true}
	generated := project.ConfigurationWithoutNPMLock(stacks)
	identical := string(generated[name])
	if identical == "" {
		t.Fatalf("fake configuration did not generate %s", name)
	}
	clean := diskFixture(t, map[string][]byte{"index.ts": nil})
	if failure := clean.Configure(t.Context(), stacks); failure != nil {
		t.Fatal(failure)
	}
	want := clean.snapshot()
	for adapter, open := range map[string]func(*testing.T, map[string][]byte) fixture{
		"disk": diskFixture,
		"fake": fakeFixture,
	} {
		t.Run(adapter, func(t *testing.T) {
			merging := open
			if adapter == "fake" {
				merging = fakeMiseFixture
			}
			t.Run("identical", func(t *testing.T) {
				p := open(t, map[string][]byte{"index.ts": nil, name: []byte(identical)})
				if failure := p.Configure(t.Context(), stacks); failure != nil {
					t.Fatalf("configuring with identical %s: %v", name, failure)
				}
				assertSnapshot(t, p, want)
			})
			t.Run("changed", func(t *testing.T) {
				checkOwnedConfiguration(t, open, name, identical+"# user edit\n", "index.ts", stacks)
			})
			t.Run("graph of an earlier release", func(t *testing.T) {
				p := merging(t, earlierRelease(want, name, identical, earlierGraph))
				if failure := p.Configure(t.Context(), stacks); failure != nil {
					t.Fatalf("configuring over the graph an earlier release wrote: %v", failure)
				}
				if got := p.snapshot().files[name]; got != identical {
					t.Errorf("%s = %q, want the graph this release writes", name, got)
				}
			})
			t.Run("edited graph of an earlier release", func(t *testing.T) {
				p := merging(t, earlierRelease(want, name, identical, earlierGraph+"# user edit\n"))
				before := p.snapshot()
				assertConfigurationFailure(t, p.Configure(t.Context(), stacks), name+" already exists")
				assertSnapshot(t, p, before)
			})
			t.Run("edited manifest of an earlier release", func(t *testing.T) {
				manifest := path.Dir(name) + "/package.json"
				files := earlierRelease(want, name, identical, earlierGraph)
				files[manifest] = append(files[manifest], "# user edit\n"...)
				p := merging(t, files)
				before := p.snapshot()
				assertConfigurationFailure(t, p.Configure(t.Context(), stacks), manifest+" already exists")
				assertSnapshot(t, p, before)
			})
		})
	}
}

// earlierGraph is a graph an earlier release wrote, which has no header and differs from
// the one this release writes at the same path.
const earlierGraph = "lockfileVersion: '9.0'\npackages: {}\n"

// earlierRelease is the project init wrote, as an earlier release would have: the graph
// called name holds graph, and mise.lock pins that folder's graph as earlierGraph.
func earlierRelease(written projectState, name, current, graph string) map[string][]byte {
	files := make(map[string][]byte)
	for file, data := range written.files {
		if !strings.HasSuffix(file, "/") {
			files[file] = []byte(data)
		}
	}
	files[name] = []byte(graph)
	digest := func(text string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(text))) }
	files["mise.lock"] = []byte(strings.Replace(written.files["mise.lock"], digest(current), digest(earlierGraph), 1))
	return files
}

func checkOwnedConfiguration(t *testing.T, open func(*testing.T, map[string][]byte) fixture,
	name, contents, source string, stacks port.Stacks,
) {
	t.Helper()
	p := open(t, map[string][]byte{source: nil, name: []byte(contents)})
	before := p.snapshot()
	assertConfigurationFailure(t, p.Configure(t.Context(), stacks), name+" already exists")
	assertSnapshot(t, p, before)
}

func assertConfigurationFailure(t *testing.T, failure port.Failure, message string) {
	t.Helper()
	var failed port.Failed
	if !errors.As(failure, &failed) || !strings.Contains(failed.Detail, message) {
		t.Errorf("expected configuration failure mentioning %q, got %v", message, failure)
	}
}

func checkTraversal(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil, "vendor/ignored.go": nil})
	var visited []string
	if err := p.Visit(t.Context(), func(name string) bool {
		visited = append(visited, name)
		return true
	}); err != nil || !slices.Equal(visited, []string{"fixture.go"}) {
		t.Errorf("Visit = %v, files %q, want only fixture.go", err, visited)
	}
	p = open(t, map[string][]byte{"vendor": nil, "src/index.ts": nil})
	visited = nil
	if err := p.Visit(t.Context(), func(name string) bool {
		visited = append(visited, name)
		return false
	}); err != nil || len(visited) != 1 {
		t.Errorf("Visit = %v, files %q, want one visit before stopping", err, visited)
	}
}

func checkCancellation(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	failure := p.Visit(ctx, func(string) bool {
		cancel()
		return false
	})
	assertCancelled(t, failure)
	assertCancelled(t, p.Visit(ctx, func(string) bool {
		t.Error("cancelled traversal called the visitor")
		return true
	}))
	assertCancelled(t, p.Configure(ctx, port.Stacks{Go: true}))
	assertSnapshot(t, p, projectState{files: map[string]string{"fixture.go": ""}})
}

func assertCancelled(t *testing.T, failure port.Failure) {
	t.Helper()
	var cancelled port.Cancelled
	if !errors.As(failure, &cancelled) || cancelled.Error() != "interrupted" {
		t.Errorf("expected cancelled failure, got %v", failure)
	}
}

func checkIdempotence(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil})
	stacks := port.Stacks{Go: true}
	if err := p.Configure(t.Context(), stacks); err != nil {
		t.Fatal(err)
	}
	configured := p.snapshot()
	if !configured.configured {
		t.Fatal("configuration is missing")
	}
	if err := p.Configure(t.Context(), stacks); err != nil {
		t.Fatal(err)
	}
	assertSnapshot(t, p, configured)
}

func checkConflict(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil, "mise.toml/owned.txt": nil})
	before := p.snapshot()
	assertConfigurationFailure(t, p.Configure(t.Context(), port.Stacks{Go: true}), "mise.toml already exists")
	assertSnapshot(t, p, before)
}

func checkLockConflict(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": nil, "mise.lock/owned.txt": nil})
	before := p.snapshot()
	assertConfigurationFailure(t, p.Configure(t.Context(), port.Stacks{Go: true}), "mise.lock already exists")
	assertSnapshot(t, p, before)
}

func checkGoConfigConflict(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	const owned = "version: \"1\"\nlinters:\n  default: none\n"
	p := open(t, map[string][]byte{"fixture.go": nil, ".golangci.yml": []byte(owned)})
	failure := p.Configure(t.Context(), port.Stacks{Go: true})
	var failed port.Failed
	if !errors.As(failure, &failed) || !strings.Contains(failed.Error(), ".golangci.yml") {
		t.Errorf("expected a refusal naming .golangci.yml, got %v", failure)
	}
	assertSnapshot(t, p, projectState{files: map[string]string{"fixture.go": "", ".golangci.yml": owned}})
}

func checkUnselectedGoConfig(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	const owned = "version: \"2\"\nlinters:\n  default: none\n"
	p := open(t, map[string][]byte{"README.md": nil, ".golangci.yml": []byte(owned)})
	if err := p.Configure(t.Context(), port.Stacks{Prose: true}); err != nil {
		t.Fatalf("configuring prose with an existing Go config: %v", err)
	}
	if got := p.snapshot().files[".golangci.yml"]; got != owned {
		t.Errorf(".golangci.yml = %q, want %q", got, owned)
	}
}

func checkBlockedNPMLockDirectory(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	for _, name := range []string{".mise", ".mise/locks"} {
		t.Run(name, func(t *testing.T) {
			p := open(t, map[string][]byte{"index.ts": []byte("export {}\n"), name: []byte("owned\n")})
			before := p.snapshot()
			failure := domain.Initialize(t.Context(), p)
			assertConfigurationFailure(t, failure, name+" must be a project directory")
			assertSnapshot(t, p, before)
		})
	}
}

// checkBlockedReuseLockDirectory: every project pins reuse, so a file where its lock folder's
// parent must be is refused and nothing is written, as for the npm tools' folders.
func checkBlockedReuseLockDirectory(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"fixture.go": []byte("package fixture\n"), ".mise": []byte("owned\n")})
	before := p.snapshot()
	failure := domain.Initialize(t.Context(), p)
	assertConfigurationFailure(t, failure, ".mise must be a project directory")
	assertSnapshot(t, p, before)
}

func checkBlockedNPMSidecarDirectory(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	for _, name := range []string{".mise/locks/npm-oxlint", ".mise/locks/npm-interfere-landmines"} {
		t.Run(name, func(t *testing.T) {
			p := open(t, map[string][]byte{"index.ts": []byte("export {}\n"), name: []byte("owned sidecar path\n")})
			before := p.snapshot()
			failure := domain.Initialize(t.Context(), p)
			assertConfigurationFailure(t, failure, name+" must be a project directory")
			assertSnapshot(t, p, before)
		})
	}
}

func assertSnapshot(t *testing.T, p fixture, expected projectState) {
	t.Helper()
	actual := p.snapshot()
	if actual.configured != expected.configured {
		t.Errorf("project configured = %t, want %t", actual.configured, expected.configured)
	}
	if !maps.Equal(actual.files, expected.files) {
		t.Errorf("project files changed unexpectedly: got %v, want %v",
			slices.Sorted(maps.Keys(actual.files)), slices.Sorted(maps.Keys(expected.files)))
	}
}

func diskFixture(t *testing.T, sources map[string][]byte) fixture {
	t.Helper()
	root := t.TempDir()
	for name, data := range sources {
		filename := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	return fixture{project.Disk{Roles: rolesconfig.Store{}}, func() projectState {
		files := make(map[string]string)
		err := fs.WalkDir(os.DirFS(root), ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil || name == "." {
				return err
			}
			if entry.IsDir() {
				files[name+"/"] = ""
				return nil
			}
			data, err := os.ReadFile(filepath.Join(root, name))
			files[name] = string(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return projectState{files: files, configured: files["mise.toml"] != "" && files[".reviewdog.yml"] != ""}
	}}
}

func fakeFixture(_ *testing.T, sources map[string][]byte) fixture {
	p := &porttest.Project{Files: sources, Render: project.ConfigurationWithoutNPMLock, MergeFloors: project.MergeFloors, LockedSidecar: project.LockedSidecar}
	return fixture{p, func() projectState {
		files := make(map[string]string)
		for name, data := range p.Files {
			files[name] = string(data)
			for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
				files[dir+"/"] = ""
			}
		}
		return projectState{files: files, configured: p.Stacks != (port.Stacks{})}
	}}
}

func checkGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	none := open(t, map[string][]byte{"fixture.go": nil})
	if data, failure := none.GoMod(t.Context()); data != nil || failure != nil {
		t.Errorf("GoMod without a go.mod = %q, %v, want nil and no failure", data, failure)
	}
	p := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "sub/go.mod": []byte("module other\n")})
	if data, failure := p.GoMod(t.Context()); string(data) != "module example.invalid/m\n" || failure != nil {
		t.Errorf("GoMod = %q, %v, want the root's go.mod", data, failure)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, failure := p.GoMod(ctx); failure != (port.Cancelled{}) {
		t.Errorf("GoMod with a done context = %v, want Cancelled", failure)
	}
}

func checkPackages(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{
		"main.go": nil, "a/b/one.go": nil, "a/b/two_test.go": nil, "a/doc.md": nil, "z/z.go": nil,
		"vendor/v/v.go": nil, "node_modules/n/n.go": nil, ".git/hook.go": nil, "c/readme.txt": nil,
	})
	got, failure := p.Packages(t.Context())
	if want := []string{".", "a/b", "z"}; failure != nil || !slices.Equal(got, want) {
		t.Errorf("Packages = %q, %v, want %q", got, failure, want)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, failure := p.Packages(ctx); failure != (port.Cancelled{}) {
		t.Errorf("Packages with a done context = %v, want Cancelled", failure)
	}
}

const policyFile = ".anti-slop/go-arch-lint.yml"
const policyHeader = "# Written by anti-slop init from the roles in anti-slop.yaml. Edit them there.\n"

func initRoles(t *testing.T, p port.Project, roles ...string) port.Failure {
	t.Helper()
	_, failure := domain.Run(t.Context(), p, domain.Request{Roles: roles})
	return failure
}

func checkPolicyFollowsRoles(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, "b/b.go": nil})
	run := func(roles ...string) string {
		t.Helper()
		if failure := initRoles(t, p, roles...); failure != nil {
			t.Fatal(failure)
		}
		return p.snapshot().files[policyFile]
	}
	if got := run(); got != "" {
		t.Errorf("no roles wrote %q", got)
	}
	first := run("features:a=a")
	if !strings.HasPrefix(first, policyHeader) || !strings.Contains(first, "\"feature-a\":\n    in:\n      - \"a\"\n") {
		t.Fatalf("the policy is %q, want init's header and feature-a over a", first)
	}
	if again := run("features:a=a"); again != first {
		t.Errorf("the same roles rewrote the policy as %q", again)
	}
	if second := run("features:a=b"); !strings.Contains(second, "\"feature-a\":\n    in:\n      - \"b\"\n") || second == first {
		t.Errorf("new roles left the policy as %q", second)
	}
	if got := run("features:a=nothing"); got != "" {
		t.Errorf("roles without a package left the policy as %q", got)
	}
	if _, present := p.snapshot().files[policyFile]; present {
		t.Error("roles without a package left the policy file")
	}
	for name := range p.snapshot().files {
		if strings.Contains(name, ".anti-slop-") {
			t.Errorf("configuration left the staging file %s", name)
		}
	}
}

func checkPolicyOfAProjectWithoutAGoMod(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	ours := policyHeader + "version: 3\n"
	p := open(t, map[string][]byte{"a/a.go": nil, policyFile: []byte(ours)})
	if failure := initRoles(t, p, "entry=a"); failure != nil {
		t.Fatal(failure)
	}
	if got := p.snapshot().files[policyFile]; got != ours {
		t.Errorf("a project without a go.mod changed the policy to %q", got)
	}
}

func checkForeignPolicy(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	const owned = "version: 3\n"
	p := open(t, map[string][]byte{"go.mod": []byte("module example.invalid/m\n"), "a/a.go": nil, policyFile: []byte(owned)})
	before := p.snapshot()
	assertConfigurationFailure(t, initRoles(t, p, "features:a=a"), policyFile+" already exists")
	assertSnapshot(t, p, before)
	if failure := initRoles(t, p); failure != nil {
		t.Fatalf("init without roles beside someone else's policy: %v", failure)
	}
	if got := p.snapshot().files[policyFile]; got != owned {
		t.Errorf("init changed a policy it did not write to %q", got)
	}
}

const (
	configHeader = "# Written by anti-slop init. Delete this line to make the file yours.\n"
	refusal      = "A file from a release before headers can be deleted so init writes it again"
)

func checkHeaderedFilesAreReplaced(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	stacks := port.Stacks{Go: true}
	generated := project.ConfigurationWithoutNPMLock(stacks)
	for _, name := range []string{".reviewdog.yml", ".anti-slop/.gitignore", ".anti-slop/go/plugin.go", ".anti-slop/go/go.mod"} {
		t.Run(name, func(t *testing.T) {
			first, _, _ := strings.Cut(string(generated[name]), "\n")
			if !strings.Contains(first, "anti-slop init") {
				t.Fatalf("%s starts with %q, which does not name init", name, first)
			}
			p := open(t, map[string][]byte{"fixture.go": nil, name: []byte(first + "\nan older release\n")})
			if failure := p.Configure(t.Context(), stacks); failure != nil {
				t.Fatalf("configuring beside an older %s that has init's header: %v", name, failure)
			}
			if got := p.snapshot().files[name]; got != string(generated[name]) {
				t.Errorf("%s = %q, want the generated file", name, got)
			}
		})
	}
}

func checkHeaderlessFilesAreRefused(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	for _, name := range []string{".reviewdog.yml", ".anti-slop/.gitignore", ".anti-slop/go/plugin.go"} {
		t.Run(name, func(t *testing.T) {
			owned := "an older release's file, or the project's own\n"
			p := open(t, map[string][]byte{"fixture.go": nil, name: []byte(owned)})
			before := p.snapshot()
			failure := p.Configure(t.Context(), port.Stacks{Go: true})
			assertConfigurationFailure(t, failure, name+" already exists")
			assertConfigurationFailure(t, failure, refusal)
			assertSnapshot(t, p, before)
		})
	}
}

// checkStarterIsTheProjects: REUSE.toml is written when the project has none, and a later init
// keeps it as the project edited it, however it differs and whatever its first line says.
func checkStarterIsTheProjects(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{"README.md": []byte("# Docs\n")})
	if failure := p.Configure(t.Context(), port.Stacks{Prose: true}); failure != nil {
		t.Fatalf("init without a REUSE.toml: %v", failure)
	}
	if got := p.snapshot().files["REUSE.toml"]; !strings.HasPrefix(got, "# ") || !strings.Contains(got, "version = 1\n") {
		t.Fatalf("init wrote REUSE.toml %q, want a version 1 starter", got)
	}
	for _, edited := range []string{"version = 1\n", "# Written by anti-slop init. Delete this line to make the file yours.\nversion = 1\n"} {
		p := open(t, map[string][]byte{"README.md": []byte("# Docs\n"), "REUSE.toml": []byte(edited)})
		if failure := p.Configure(t.Context(), port.Stacks{Prose: true}); failure != nil {
			t.Fatalf("init with the project's REUSE.toml: %v", failure)
		}
		if got := p.snapshot().files["REUSE.toml"]; got != edited {
			t.Errorf("init changed the project's REUSE.toml to %q, want %q", got, edited)
		}
	}
}

func checkCompanionsFollowTheirHeader(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	stacks := port.Stacks{Go: true}
	generated := project.ConfigurationWithoutNPMLock(stacks)
	const module, sum, licence = ".anti-slop/go/go.mod", ".anti-slop/go/go.sum", ".anti-slop/go/LICENSE"
	t.Run("beside a go.mod that has the header", func(t *testing.T) {
		if _, onDisk := open(t, nil).Project.(project.Disk); !onDisk {
			t.Skip("the fake does not model the files that follow go.mod's header")
		}
		p := open(t, map[string][]byte{"fixture.go": nil, module: generated[module], sum: []byte("an older release\n"), licence: []byte("an older release\n")})
		if failure := p.Configure(t.Context(), stacks); failure != nil {
			t.Fatalf("configuring beside an older checksum file: %v", failure)
		}
		files := p.snapshot().files
		if files[sum] != string(generated[sum]) || files[licence] != string(generated[licence]) {
			t.Errorf("go.sum = %q and LICENSE = %q, want the generated files", files[sum], files[licence])
		}
	})
	t.Run("with no go.mod", func(t *testing.T) {
		p := open(t, map[string][]byte{"fixture.go": nil, sum: []byte("the project's\n")})
		before := p.snapshot()
		assertConfigurationFailure(t, p.Configure(t.Context(), stacks), sum+" already exists")
		assertSnapshot(t, p, before)
	})
	t.Run("beside a go.mod the project took", func(t *testing.T) {
		p := open(t, map[string][]byte{"fixture.go": nil, module: []byte("module mine\n"), sum: []byte("an older release\n")})
		before := p.snapshot()
		assertConfigurationFailure(t, p.Configure(t.Context(), stacks), module+" already exists")
		assertSnapshot(t, p, before)
	})
}

func checkManifests(t *testing.T, open func(*testing.T, map[string][]byte) fixture) {
	t.Helper()
	p := open(t, map[string][]byte{
		"package.json":                []byte(`{"name": "root", "devDependencies": {"typescript": "^5"}}`),
		"apps/web/package.json":       []byte(`{"name": "@app/web", "dependencies": {"react": "1"}, "peerDependencies": {"react-dom": "1"}, "optionalDependencies": {"fsevents": "1"}, "devDependencies": {"react": "1"}}`),
		"apps/web/src/a.ts":           nil,
		"node_modules/n/package.json": []byte(`{"name": "n"}`),
		"vendor/v/package.json":       []byte(`{"name": "v"}`),
	})
	got, failure := p.Manifests(t.Context())
	want := []rolesport.Manifest{
		{Dir: ".", Name: "root", Dependencies: []string{"typescript"}},
		{Dir: "apps/web", Name: "@app/web", Dependencies: []string{"fsevents", "react", "react-dom"}},
	}
	if failure != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Manifests = %+v, %v, want %+v", got, failure, want)
	}
	bad := open(t, map[string][]byte{"a/package.json": []byte(`{"dependencies": {"a*b": "1"}}`)})
	if _, failure := bad.Manifests(t.Context()); !errors.As(failure, new(port.Failed)) || !strings.Contains(failure.Error(), "a/package.json") {
		t.Errorf("Manifests with a dependency that is no package name = %v, want a failure naming a/package.json", failure)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, failure := p.Manifests(ctx); failure != (port.Cancelled{}) {
		t.Errorf("Manifests with a done context = %v, want Cancelled", failure)
	}
}
