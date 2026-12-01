package porttest_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port/porttest"
)

func TestFakeStoreMeetsTheContract(t *testing.T) {
	porttest.Contract(t, func() port.Store { return &porttest.Store{} })
}

// recorder collects what the contract suite reports.
type recorder struct{ errors []string }

func (*recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

// quirk is a store that breaks the contract in the one way its fields say.
type quirk struct {
	porttest.Store
	hasAlways   bool
	saveFails   bool
	forgets     bool
	ignoresDone bool
}

func (q *quirk) Load(ctx context.Context) (port.Config, bool, port.Failure) {
	if q.ignoresDone {
		ctx = context.Background()
	}
	c, has, failure := q.Store.Load(ctx)
	if q.forgets {
		return port.Config{}, true, failure
	}
	return c, has || q.hasAlways, failure
}

func (q *quirk) Save(ctx context.Context, c port.Config) port.Failure {
	if q.saveFails {
		return port.Failed{Detail: "refused"}
	}
	if q.ignoresDone {
		ctx = context.Background()
	}
	return q.Store.Save(ctx, c)
}

func TestContractNamesEachBreach(t *testing.T) {
	cases := []struct {
		name   string
		quirk  quirk
		expect []string
	}{
		{"a store that holds a configuration from the start", quirk{hasAlways: true},
			[]string{"Load on an empty project"}},
		{"a store whose save fails", quirk{saveFails: true},
			[]string{"Save = refused, want no failure", "Save with a done context = refused, want Cancelled"}},
		{"a store that loads something else than it saved", quirk{forgets: true},
			[]string{"Load on an empty project", "Load after Save", "Save with a done context kept a configuration"}},
		{"a store that ignores a done context", quirk{ignoresDone: true},
			[]string{"Load with a done context", "Save with a done context = <nil>", "Save with a done context kept a configuration"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r recorder
			porttest.Contract(&r, func() port.Store { q := tc.quirk; return &q })
			for _, want := range tc.expect {
				if !slices.ContainsFunc(r.errors, func(got string) bool { return strings.Contains(got, want) }) {
					t.Errorf("the contract did not report %q; it reported %q", want, r.errors)
				}
			}
		})
	}
}
