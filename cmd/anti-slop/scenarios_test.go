package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"github.com/donvargaxdev/anti-slop/features"
	checking "github.com/donvargaxdev/anti-slop/internal/engine/checking/port"
	checkingtest "github.com/donvargaxdev/anti-slop/internal/engine/checking/port/porttest"
	"github.com/donvargaxdev/anti-slop/internal/engine/counting/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/counting/port/porttest"
	projecttest "github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
)

// The feature files run in process (decision 14): the steps of package
// features, through a driver that keeps every file in memory and runs
// anti-slop through run with buffers and porttest's fake Files. This
// is the default and builds no binary. The binary driver (features.TestFeatures)
// runs the same scenarios against the built program where CI opts in; a
// scenario only it can hold carries @binary-only and is left out here, never
// copied.
//
//	go test ./cmd/anti-slop -count=1 -run '^TestScenarios$'
//	go test ./cmd/anti-slop -count=1 -run '^TestScenarios$' -scenarios=<regexp>
//
// -shard=i/n and -timings=<file> work here as they do there.

func TestScenarios(t *testing.T) {
	filter, err := features.TagFilter(features.Selection(), filepath.Join("..", "..", "features"), features.BinaryOnly)
	if err != nil {
		t.Fatal(err)
	}
	if err := features.Begin(); err != nil {
		t.Fatal(err)
	}
	suite := godog.TestSuite{
		Name:                "anti-slop in process",
		ScenarioInitializer: func(sc *godog.ScenarioContext) { features.Initialize(sc, &memory{}) },
		Options: &godog.Options{
			Format:      "pretty",
			Paths:       []string{filepath.Join("..", "..", "features")},
			Tags:        filter,
			Strict:      true,
			Concurrency: 1,
			TestingT:    t,
		},
	}
	failed := suite.Run() != 0
	if err := features.End(); err != nil {
		t.Error(err)
	}
	if failed {
		t.Fatal("a scenario failed")
	}
}

// memory is the in-process driver: one scenario's files and folders, held in
// memory by the path a scenario names, which the fake Files answers for.
// Nothing it does reaches the disk.
type memory struct {
	files   map[string][]byte
	folders map[string]bool
}

var _ features.Driver = (*memory)(nil)

func (m *memory) Setup() error {
	m.files, m.folders = map[string][]byte{}, map[string]bool{}
	return nil
}

func (*memory) Teardown() {}

func (m *memory) Write(name string, data []byte) error {
	m.files[name] = data
	return nil
}

// Mkdir makes a folder, which cannot be read as a file: the fake is told so,
// as the disk's read of a directory fails.
func (m *memory) Mkdir(name string) error {
	m.folders[name] = true
	return nil
}

// Run runs anti-slop through run, in process, over the fakes
// inProcessAdapters binds, in the clean environment a scenario expects: no
// ANTI_SLOP_ variable of the caller's, and the run's own set.
func (m *memory) Run(r features.Run) (features.Result, error) {
	restore := cleanEnv(r.Env)
	defer restore()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), r.Args, strings.NewReader(r.Stdin), &stdout, &stderr, m.inProcessAdapters())
	return features.Result{Exit: code, Stdout: stdout.String(), Stderr: stderr.String()}, nil
}

// inProcessAdapters is diskAdapters' twin: every port bound to porttest's
// fake over the memory.
func (m *memory) inProcessAdapters() adapters {
	failures := map[string]port.ReadFailure{}
	for name := range m.folders {
		failures[name] = porttest.Unreadable(name)
	}
	return withFakeCheckers(adapters{
		Files:   porttest.Files{Data: m.files, Failures: failures},
		Project: &projecttest.Project{Files: m.files},
	}, checkingtest.Checker{})
}

// Bind the same fake to every checker port so tests can run before a new
// checker command and its adapter field are added.
func withFakeCheckers(a adapters, checker checkingtest.Checker) adapters {
	fields := reflect.ValueOf(&a).Elem()
	for i := range fields.NumField() {
		field := fields.Field(i)
		if field.Type() == reflect.TypeFor[checking.Checker]() {
			field.Set(reflect.ValueOf(checker))
		}
	}
	return a
}

// cleanEnv unsets every ANTI_SLOP_ variable and sets the run's, and
// returns what puts the caller's back.
func cleanEnv(vars []features.Variable) func() {
	saved := map[string]*string{}
	save := func(name string) {
		if _, done := saved[name]; done {
			return
		}
		if value, ok := os.LookupEnv(name); ok {
			saved[name] = &value
		} else {
			saved[name] = nil
		}
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "ANTI_SLOP_") {
			save(name)
			_ = os.Unsetenv(name)
		}
	}
	for _, v := range vars {
		save(v.Name)
		_ = os.Setenv(v.Name, v.Value)
	}
	return func() {
		for name, value := range saved {
			if value == nil {
				_ = os.Unsetenv(name)
			} else {
				_ = os.Setenv(name, *value)
			}
		}
	}
}
