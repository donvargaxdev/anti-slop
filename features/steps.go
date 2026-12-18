// The steps, shared by the two drivers (decision 14); start with this file and the scenarios beside it. A Driver is where a
// scenario's folders and files live and how anti-slop runs: the
// binary driver (features_test.go) builds the program and starts it as a
// process, and the in-process driver (cmd/anti-slop's
// scenarios_test.go) calls cmd's run against the ports' fakes. The steps
// judge anti-slop by its command line, its exit code and its output
// alone, and import nothing of its code, so one set of scenarios holds under
// either. Harvested from itos's (github.com/donvargax/itos, features/
// steps_test.go) and the owner's itos-template's, its domain's steps left
// behind, and shaped as itos-cc's two drivers are.
package features

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
	toml "github.com/pelletier/go-toml/v2"
)

// stampedVersion is the version the binary under test is stamped with, as a
// release's build stamps the release's, so a scenario can tell the stamp
// from the version a build without one says. The scenarios that read it
// carry @binary-only: a run in process has no build to stamp.
const stampedVersion = "1.2.3-features"

// stampedCommit is the commit the binary under test is stamped with, as a
// release's build stamps the commit it was built from.
const stampedCommit = "0123456789abcdef0123456789abcdef01234567"

// Run holds the command words and variables added to the clean environment.
type Run struct {
	Args []string
	Env  []Variable
}

// Variable is one NAME=value a run's environment is given.
type Variable struct{ Name, Value string }

// Result is what a finished run gave.
type Result struct {
	Exit           int
	Stdout, Stderr string
}

// Driver is where a scenario's fixtures live and how anti-slop runs.
// Setup starts a scenario with nothing in it and Teardown removes what it
// made. Write makes a fixture relative to the scenario's folder.
type Driver interface {
	Setup() error
	Teardown()
	Write(name string, data []byte) error
	Run(Run) (Result, error)
}

// Workshop is what only the binary driver gives a scenario: its files read back, and the
// programs it leaves in its folder, Git and the pinned tools, run there. A scenario that needs
// it carries @binary-only.
type Workshop interface {
	Read(name string) ([]byte, error)
	// Exec runs words in the scenario's folder, with the pinned tools on the PATH, and returns
	// an error with a ToolMissing method when words[0] or one of needs is not to be found, so the
	// scenario reports skipped, not failed.
	Exec(words []string, needs ...string) (Result, error)
}

// world is one scenario's state.
type world struct {
	d            Driver
	result       Result
	outsideShard bool // the scenario is another share's (-shard): skipped, nothing set up
}

// Initialize registers the steps and the timing hooks, over d.
func Initialize(sc *godog.ScenarioContext, d Driver) {
	w := &world{d: d}
	clock := timeScenario(sc)
	defer clock.end(sc)
	sc.Before(func(ctx context.Context, s *godog.Scenario) (context.Context, error) {
		w.result = Result{}
		if w.outsideShard = !inShard(s); w.outsideShard {
			return ctx, godog.ErrSkip
		}
		return ctx, timed("(the scenario's set-up)", d.Setup)
	})
	// The scenario's error is godog's already: returned here, it would be
	// reported twice, as the hook's and as the step's.
	sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if w.outsideShard {
			return ctx, nil
		}
		_ = timed("(the scenario's clean-up)", func() error {
			d.Teardown()
			return nil
		})
		return ctx, nil
	})

	sc.Step(`^the file "([^"]*)" contains "([^"]*)"$`, func(name, line string) error {
		return w.d.Write(name, []byte(line+"\n"))
	})

	// Split before anything else is expanded, so a word with a space in it
	// stays one argument. Quotes also preserve empty words for completion
	// requests.
	sc.Step(`^anti-slop runs with "([^"]*)"$`, func(args string) error {
		return w.runWith(args, "")
	})
	sc.Step(`^anti-slop runs with "([^"]*)" and the environment "([^"]*)"$`, func(args, vars string) error {
		return w.runWith(args, vars)
	})
	sc.Step(`^it exits with code (\d+)$`, w.exitsWith)
	sc.Step(`^its standard output lists "([^"]*)"$`, func(text string) error {
		if !slices.Contains(outputLines(w.result.Stdout), text) {
			return fmt.Errorf("standard output does not list %q\n%s", text, w.report())
		}
		return nil
	})
	sc.Step(`^its standard output does not list "([^"]*)"$`, func(text string) error {
		if slices.Contains(outputLines(w.result.Stdout), text) {
			return fmt.Errorf("standard output lists %q\n%s", text, w.report())
		}
		return nil
	})
	sc.Step(`^the last line of its standard output is "([^"]*)"$`, func(text string) error {
		lines := outputLines(w.result.Stdout)
		last := strings.TrimSuffix(lines[len(lines)-1], "\r")
		if last != text {
			return fmt.Errorf("the last line of standard output is %q, not %q\n%s", last, text, w.report())
		}
		return nil
	})
	sc.Step(`^its standard output says "([^"]*)"$`, func(text string) error {
		if !strings.Contains(w.result.Stdout, text) {
			return fmt.Errorf("standard output does not say %q\n%s", text, w.report())
		}
		return nil
	})
	sc.Step(`^its standard output does not say "([^"]*)"$`, func(text string) error {
		if strings.Contains(w.result.Stdout, text) {
			return fmt.Errorf("standard output says %q\n%s", text, w.report())
		}
		return nil
	})
	sc.Step(`^its standard output is empty$`, func() error {
		if w.result.Stdout != "" {
			return fmt.Errorf("standard output is not empty\n%s", w.report())
		}
		return nil
	})
	sc.Step(`^its error output is empty$`, func() error {
		if w.result.Stderr != "" {
			return fmt.Errorf("error output is not empty\n%s", w.report())
		}
		return nil
	})
	sc.Step(`^its error output says "([^"]*)"$`, func(text string) error {
		if !strings.Contains(w.result.Stderr, text) {
			return fmt.Errorf("error output does not say %q\n%s", text, w.report())
		}
		return nil
	})
	sc.Step(`^its error output does not say "([^"]*)"$`, func(text string) error {
		if strings.Contains(w.result.Stderr, text) {
			return fmt.Errorf("error output says %q\n%s", text, w.report())
		}
		return nil
	})
	sc.Step(`^the first line of its standard output is "([^"]*)" and the stamped version$`, func(name string) error {
		return w.firstLineIs(name + " " + stampedVersion)
	})
	sc.Step(`^the second line of its standard output is "([^"]*)" and the stamped commit$`, func(word string) error {
		return w.secondLineIs(word + " " + stampedCommit)
	})

	// The --json object, as a script reads it.
	sc.Step(`^its JSON output gives the subject "([^"]*)" as "([^"]*)"$`, w.jsonGivesSubject)
	sc.Step(`^its JSON output names the problem "([^"]*)"$`, w.jsonNamesProblem)
	sc.Step(`^its JSON output gives the stamped version and commit$`, w.jsonGivesBuild)
	sc.Step(`^its JSON output reports the roles flag "([^"]*)" as (true|false)$`, w.jsonReportsRolesFlag)
	sc.Step(`^its standard output is one line$`, w.stdoutIsOneLine)

	sc.Step(`^the file "([^"]*)" is, byte for byte:$`, func(name string, doc *godog.DocString) error {
		return w.fileIs(name, doc.Content+"\n")
	})
	sc.Step(`^the file "([^"]*)" says "([^"]*)"$`, w.fileSays)
	sc.Step(`^the file "([^"]*)" says:$`, func(name string, doc *godog.DocString) error {
		return w.fileSays(name, doc.Content)
	})
	sc.Step(`^the command "([^"]*)" runs$`, func(line string) error {
		return w.exec(line)
	})
	sc.Step(`^the mise task "([^"]*)" runs$`, w.task)

	sc.Step(`^the file "([^"]*)" holds:$`, func(name string, doc *godog.DocString) error {
		return w.d.Write(name, []byte(doc.Content+"\n"))
	})
}

// runWith runs anti-slop with args, split as a scenario wrote them,
// and with each NAME=value of vars, a semicolon-separated list, set in its
// environment.
func (w *world) runWith(args, vars string) error {
	fields, err := commandWords(args)
	if err != nil {
		return err
	}
	run := Run{Args: fields}
	for _, one := range strings.Split(vars, ";") {
		if name, value, ok := strings.Cut(one, "="); ok {
			run.Env = append(run.Env, Variable{name, value})
		}
	}
	w.result, err = w.d.Run(run)
	return err
}

// commandWords splits a scenario's command line without involving a shell.
// Quotes group words and preserve an explicitly empty argument, as the
// completion protocol needs for a new token. Backslashes remain literal, so
// Windows paths survive the harness.
func commandWords(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	started := false
	for _, r := range line {
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			word.WriteRune(r)
			started = true
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			started = true
		case ' ', '\t', '\n', '\r':
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed quote in scenario command %q", line)
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

// Then steps.

func (w *world) report() string {
	return fmt.Sprintf("exit %d\n--- stdout\n%s--- stderr\n%s", w.result.Exit, w.result.Stdout, w.result.Stderr)
}

func outputLines(output string) []string {
	return strings.Split(strings.TrimSuffix(output, "\n"), "\n")
}

func (w *world) exitsWith(code int) error {
	if w.result.Exit != code {
		return fmt.Errorf("anti-slop exited %d, not %d\n%s", w.result.Exit, code, w.report())
	}
	return nil
}

// secondLineIs is whether standard output's second line is text, a missing
// line read as an empty one and a line ending in \r\n as one in \n.
func (w *world) secondLineIs(text string) error {
	_, rest, _ := strings.Cut(w.result.Stdout, "\n")
	second, _, _ := strings.Cut(rest, "\n")
	if second = strings.TrimSuffix(second, "\r"); second != text {
		return fmt.Errorf("the second line of standard output is %q, not %q\n%s", second, text, w.report())
	}
	return nil
}

// firstLineIs is whether standard output's first line is text, a line ending
// in \r\n read as one in \n.
func (w *world) firstLineIs(text string) error {
	first, _, _ := strings.Cut(w.result.Stdout, "\n")
	if first = strings.TrimSuffix(first, "\r"); first != text {
		return fmt.Errorf("the first line of standard output is %q, not %q\n%s", first, text, w.report())
	}
	return nil
}

// The JSON steps read standard output as the one object --json prints.

// json is the object standard output holds, one line of JSON as --json
// prints it.
func (w *world) json() (map[string]any, error) {
	var object map[string]any
	if err := json.Unmarshal([]byte(w.result.Stdout), &object); err != nil {
		return nil, fmt.Errorf("standard output is not one JSON object: %v\n%s", err, w.report())
	}
	return object, nil
}

// jsonNamesProblem is whether the object's problems list one with that rule.
func (w *world) jsonNamesProblem(rule string) error {
	object, err := w.json()
	if err != nil {
		return err
	}
	problems, _ := object["problems"].([]any)
	for _, one := range problems {
		problem, _ := one.(map[string]any)
		if problem["rule"] == rule {
			return nil
		}
	}
	return fmt.Errorf("no problem of the JSON output has the rule %q\n%s", rule, w.report())
}

// jsonGivesSubject is whether the object's one problem holds the key, beside
// its rule, message and fix, as the value: what the problem is about, which a
// script reads without parsing a sentence.
func (w *world) jsonGivesSubject(key, value string) error {
	object, err := w.json()
	if err != nil {
		return err
	}
	problems, _ := object["problems"].([]any)
	for _, one := range problems {
		problem, _ := one.(map[string]any)
		if problem[key] == value {
			return nil
		}
	}
	return fmt.Errorf("no problem of the JSON output has %s %q\n%s", key, value, w.report())
}

// jsonReportsRolesFlag is whether the roles object of the JSON output holds
// the key, and holds it as the boolean the scenario names. A missing key is a
// failure, so a flag the command does not report yet cannot pass as false.
func (w *world) jsonReportsRolesFlag(key, want string) error {
	object, err := w.json()
	if err != nil {
		return err
	}
	roles, _ := object["roles"].(map[string]any)
	got, ok := roles[key].(bool)
	if !ok || strconv.FormatBool(got) != want {
		return fmt.Errorf("the roles object of the JSON output has %s %v, not %s\n%s", key, roles[key], want, w.report())
	}
	return nil
}

// jsonGivesBuild is whether the success object of version --json is schema
// 1 and ok, and gives the version and the commit the harness stamped.
func (w *world) jsonGivesBuild() error {
	object, err := w.json()
	if err != nil {
		return err
	}
	for _, want := range []struct {
		key  string
		want any
	}{
		{"schema", 1.0},
		{"ok", true},
		{"version", stampedVersion},
		{"commit", stampedCommit},
	} {
		if got := object[want.key]; got != want.want {
			return fmt.Errorf("the JSON output's %s is %v, not %v\n%s", want.key, got, want.want, w.report())
		}
	}
	return nil
}

// stdoutIsOneLine is whether standard output is exactly one line, ended by
// its newline, as --json prints its object.
func (w *world) stdoutIsOneLine() error {
	if strings.Count(w.result.Stdout, "\n") != 1 || !strings.HasSuffix(w.result.Stdout, "\n") {
		return fmt.Errorf("standard output is not one line\n%s", w.report())
	}
	return nil
}

// The steps of a scenario that reads the files init wrote and runs the programs beside it.

func (w *world) workshop() (Workshop, error) {
	shop, ok := w.d.(Workshop)
	if !ok {
		return nil, errors.New("this driver cannot read files or run other programs: tag the scenario @binary-only")
	}
	return shop, nil
}

// fileIs is whether the scenario's file holds exactly want.
func (w *world) fileIs(name, want string) error {
	shop, err := w.workshop()
	if err != nil {
		return err
	}
	got, err := shop.Read(name)
	if err != nil {
		return err
	}
	if string(got) != want {
		return fmt.Errorf("%s is not as it was, byte for byte\n--- want\n%s--- got\n%s", name, want, got)
	}
	return nil
}

// fileSays is whether the scenario's file contains text.
func (w *world) fileSays(name, text string) error {
	shop, err := w.workshop()
	if err != nil {
		return err
	}
	got, err := shop.Read(name)
	if err != nil {
		return err
	}
	if !strings.Contains(string(got), text) {
		return fmt.Errorf("%s does not say %q\n%s", name, text, got)
	}
	return nil
}

// exec runs a command line of words, split as a scenario wrote them and run without a shell,
// and keeps what it gave for the steps that read a run's result.
func (w *world) exec(line string) error {
	words, err := commandWords(line)
	if err != nil {
		return err
	}
	return w.execWords(words)
}

// execWords runs words and keeps the result. A program the machine lacks skips the scenario, except in CI (the CI variable set), where it fails so a job that forgot to install a tool cannot pass without running the scenario.
func (w *world) execWords(words []string, needs ...string) error {
	shop, err := w.workshop()
	if err != nil {
		return err
	}
	w.result, err = shop.Exec(words, needs...)
	var missing interface{ ToolMissing() }
	if errors.As(err, &missing) && os.Getenv("CI") == "" {
		return godog.ErrSkip
	}
	return err
}

// task runs the command of a task of mise.toml in the scenario's folder, by the shell, as mise does
// when it runs a one-line task.
func (w *world) task(name string) error {
	shop, err := w.workshop()
	if err != nil {
		return err
	}
	manifest, err := shop.Read("mise.toml")
	if err != nil {
		return err
	}
	var parsed struct {
		Tasks map[string]struct{ Run string }
	}
	if err := toml.Unmarshal(manifest, &parsed); err != nil {
		return fmt.Errorf("mise.toml is not TOML: %w", err)
	}
	command := parsed.Tasks[name].Run
	if command == "" {
		return fmt.Errorf("mise.toml has no task %q with a run line", name)
	}
	// The first word of a task is the pinned tool it runs.
	return w.execWords([]string{"sh", "-c", command}, strings.Fields(command)[0])
}
