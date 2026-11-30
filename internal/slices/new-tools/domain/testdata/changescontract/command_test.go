package changescontract

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/cli"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/command"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/new-tools/port/porttest"
)

func TestCommandQuotesControlCharacters(t *testing.T) {
	file := scriptFile
	file.Path = "tools/bin/new\ncheck"
	changes := porttest.Changes{Base: base, Head: []port.File{file}}
	var out, stderr bytes.Buffer
	ui := cli.UI{Stdout: &out, Stderr: &stderr}
	cmd := command.CLI{Base: base, DecisionsDir: "docs/decisions"}
	if code := cmd.Run(t.Context(), &ui, changes); code != 0 || stderr.Len() != 0 ||
		!strings.HasPrefix(out.String(), `"tools/bin/new\ncheck": new-tools:`) {
		t.Errorf("expected a quoted path and exit 0, got exit %d, stdout %q, stderr %q", code, &out, &stderr)
	}
}

func TestCommandFailures(t *testing.T) {
	cmd := command.CLI{Base: base, DecisionsDir: "docs/decisions"}
	changes := porttest.Changes{Base: base, Head: []port.File{scriptFile}}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		changes port.Changes
		code    int
		message string
	}{
		{name: "cancelled", ctx: cancelled, changes: changes, code: 130, message: "interrupted"},
		{name: "output failure", ctx: t.Context(), changes: changes, code: 100, message: io.ErrClosedPipe.Error()},
		{name: "unknown failure", ctx: t.Context(), changes: unknownChanges{}, code: 100, message: "unclassified change failure"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			ui := cli.UI{Stdout: closedOutput{}, Stderr: &stderr}
			if code := cmd.Run(tc.ctx, &ui, tc.changes); code != tc.code || !strings.Contains(stderr.String(), tc.message) {
				t.Errorf("expected exit %d and diagnostic containing %q, got exit %d and %q", tc.code, tc.message, code, &stderr)
			}
		})
	}
}

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

type unknownFailure struct{ port.Failure }

type unknownChanges struct{}

func (unknownChanges) Read(context.Context, string, string) (port.Snapshot, port.Failure) {
	return port.Snapshot{}, unknownFailure{}
}
