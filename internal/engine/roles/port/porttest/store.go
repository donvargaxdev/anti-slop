// Package porttest holds the Store fake and the contract suite every Store
// meets.
package porttest

import (
	"context"
	"reflect"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
)

// Store keeps the configuration in memory.
type Store struct {
	Config port.Config
	Has    bool
}

var _ port.Store = (*Store)(nil)

func (s *Store) Load(ctx context.Context) (port.Config, bool, port.Failure) {
	if ctx.Err() != nil {
		return port.Config{}, false, port.Cancelled{}
	}
	return s.Config, s.Has, nil
}

func (s *Store) Save(ctx context.Context, c port.Config) port.Failure {
	if ctx.Err() != nil {
		return port.Cancelled{}
	}
	s.Config, s.Has = c, true
	return nil
}

// Reporter is the small test API the contract suite needs, so a *testing.T
// satisfies it and the suite imports no testing package.
type Reporter interface {
	Helper()
	Errorf(string, ...any)
}

// Contract holds every port.Store to the same behavior: a project with no
// configuration has none, what is saved is loaded back, saving it again
// changes nothing, and a done context stops either call. open returns a store
// over an empty project for each call.
func Contract(t Reporter, open func() port.Store) {
	t.Helper()
	checkEmpty(t, open())
	checkRoundTrip(t, open())
	checkDone(t, open())
}

func sample() port.Config {
	return port.Config{Version: port.Version, Go: port.Go{
		Module: "example.invalid/m",
		Roles:  []port.Role{{Name: "domain", Paths: []string{"core/**", "model"}}},
		Slices: []port.Slice{{Name: "billing", Paths: []string{"billing/**"}}},
	}}
}

func checkEmpty(t Reporter, s port.Store) {
	t.Helper()
	if _, has, failure := s.Load(context.Background()); has || failure != nil {
		t.Errorf("Load on an empty project = has %v, %v, want none and no failure", has, failure)
	}
}

func checkRoundTrip(t Reporter, s port.Store) {
	t.Helper()
	want := sample()
	for range 2 {
		if failure := s.Save(context.Background(), want); failure != nil {
			t.Errorf("Save = %v, want no failure", failure)
			return
		}
		got, has, failure := s.Load(context.Background())
		if !has || failure != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Load after Save = %+v, has %v, %v, want %+v", got, has, failure, want)
		}
	}
}

func checkDone(t Reporter, s port.Store) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, failure := s.Load(ctx); failure != (port.Cancelled{}) {
		t.Errorf("Load with a done context = %v, want Cancelled", failure)
	}
	if failure := s.Save(ctx, sample()); failure != (port.Cancelled{}) {
		t.Errorf("Save with a done context = %v, want Cancelled", failure)
	}
	if _, has, _ := s.Load(context.Background()); has {
		t.Errorf("Save with a done context kept a configuration")
	}
}
