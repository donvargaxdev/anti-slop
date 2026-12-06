package domain

import (
	"context"
	"errors"
	"strings"
	"testing"

	rolesport "github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	rolestest "github.com/donvargaxdev/anti-slop/internal/engine/roles/port/porttest"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
	"github.com/donvargaxdev/anti-slop/internal/slices/init/port/porttest"
)

// refusingStore keeps what it holds and fails every Save with saveFailure.
type refusingStore struct {
	rolestest.Store
	saveFailure rolesport.Failure
}

func (s *refusingStore) Save(context.Context, rolesport.Config) rolesport.Failure {
	return s.saveFailure
}

// noPackages is a project whose packages cannot be listed.
type noPackages struct{ *porttest.Project }

func (noPackages) Packages(context.Context) ([]string, port.Failure) {
	return nil, port.Failed{Detail: "cannot list"}
}

// renderGoOnly generates the one file a Go-only project is checked for.
func renderGoOnly(port.Stacks) map[string][]byte {
	return map[string][]byte{".golangci.yml": []byte("version: \"2\"\n")}
}

func goProject(store rolesport.Store) *porttest.Project {
	return &porttest.Project{
		Roles:  store,
		Files:  map[string][]byte{"go.mod": []byte("module example.test/m\n"), "a/a.go": []byte("package a\n")},
		Render: renderGoOnly,
	}
}

func TestRunRefusesAMergedConfigurationThatIsInvalid(t *testing.T) {
	stored := &rolestest.Store{Has: true, Config: rolesport.Config{
		Version: rolesport.Version,
		Go:      rolesport.Go{Roles: []rolesport.Role{{Name: "ui", Paths: []string{"a"}}}},
	}}
	files := goProject(stored)
	_, failure := Run(t.Context(), files, Request{})
	var invalid port.Invalid
	if !errors.As(failure, &invalid) || len(invalid.Problems) == 0 || !strings.Contains(invalid.Error(), `"ui"`) {
		t.Fatalf("Run = %v, want Invalid naming the role", failure)
	}
	if _, wrote := files.Files[".golangci.yml"]; wrote {
		t.Error("a refused run left configuration behind")
	}
}

func TestRunReportsWhyTheRolesCouldNotBeSaved(t *testing.T) {
	cases := []struct {
		name    string
		failure rolesport.Failure
		want    port.Failure
	}{
		{"cancelled", rolesport.Cancelled{}, port.Cancelled{}},
		{"failed", rolesport.Failed{Detail: "disk full"}, port.Failed{Detail: "disk full"}},
		{"invalid", rolesport.Invalid{Problems: []string{"a", "b"}}, port.Failed{Detail: rolesport.File + " is invalid: a; b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, failure := Run(t.Context(), goProject(&refusingStore{saveFailure: tc.failure}), Request{})
			if failure != tc.want {
				t.Errorf("Run = %#v, want %#v", failure, tc.want)
			}
		})
	}
}

func TestRunReportsWhyThePackagesCouldNotBeListed(t *testing.T) {
	_, failure := Run(t.Context(), noPackages{goProject(nil)}, Request{})
	if failure != (port.Failed{Detail: "cannot list"}) {
		t.Errorf("Run = %#v, want the listing failure", failure)
	}
}

func TestInvalidErrorJoinsItsProblems(t *testing.T) {
	if got := (port.Invalid{Problems: []string{"a", "b"}}).Error(); got != "a; b" {
		t.Errorf("Error() = %q", got)
	}
}

func TestRunLeavesTheCopiedLicenceSourcesOutOfTheGoPackages(t *testing.T) {
	files := goProject(nil)
	files.Files["third_party/licenses/github.com/hashicorp/go-memdb/memdb.go"] = []byte("package memdb\n")
	files.Files["third_party/licenses/x.go"] = []byte("package x\n")
	files.Files["third_party/other/o.go"] = []byte("package o\n")
	report, failure := Run(t.Context(), files, Request{})
	if failure != nil {
		t.Fatalf("Run = %v", failure)
	}
	var got []string
	for _, p := range report.Packages {
		got = append(got, p.Dir)
	}
	if want := "a third_party/other"; strings.Join(got, " ") != want {
		t.Errorf("packages = %v, want %q", got, want)
	}
}
