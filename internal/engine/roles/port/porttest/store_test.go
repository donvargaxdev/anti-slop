package porttest_test

import (
	"testing"

	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port"
	"github.com/donvargaxdev/anti-slop/internal/engine/roles/port/porttest"
)

func TestFakeStoreMeetsTheContract(t *testing.T) {
	porttest.Contract(t, func() port.Store { return &porttest.Store{} })
}
