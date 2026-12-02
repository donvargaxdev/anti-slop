package leave

import (
	"errors"
	"os"
	"runtime"
	"testing"
)

func try() error { return errors.New("flaky") }

func TestStopsAtFirstFailure(t *testing.T) {
	for i := 0; i < 3; i++ {
		if err := try(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoopOverValues(t *testing.T) {
	for _, n := range []int{1, 2} {
		if n == 2 {
			break
		}
	}
	for i := 0; i < 3; i++ {
		var err error
		if i > 1 && err != nil {
			continue
		}
	}
}

func TestBreakInsideSwitch(t *testing.T) {
	for i := 0; i < 3; i++ {
		var err error
		if err == nil {
			switch i {
			case 1:
				break
			}
		}
	}
}

func TestFunctionLiteralLeaves(t *testing.T) {
	for i := 0; i < 3; i++ {
		var err error
		if err == nil {
			func() { return }()
		}
		run := func() {
			if err == nil {
				return
			}
		}
		run()
	}
}

func TestNestedLoopOwnsItsBreak(t *testing.T) {
	for i := 0; i < 3; i++ {
		var err error
		if err == nil {
			for range 2 {
				break
			}
		}
	}
}

func TestSkipOnEnvironment(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if runtime.GOOS == "windows" {
		t.Skip("windows")
	}
	if os.Getenv("CI") == "" {
		t.Skipf("no %s", "CI")
	}
}

func TestSkipOutsideAnErrorCheck(t *testing.T) {
	err := try()
	if err != nil {
		t.Log(err)
	}
	t.Skip("later")
}

func TestSkipInLiteralOutsideCheck(t *testing.T) {
	if err := try(); err != nil {
		t.Run("sub", func(t *testing.T) { t.Skip("sub") })
	}
}

func TestSkipInInit(t *testing.T) {
	if func() error { t.Skip("init"); return nil }() != nil {
		t.Log("never")
	}
}

func TestNonErrorComparedWithNil(t *testing.T) {
	var p *int
	if p == nil {
		t.Skip("nil pointer")
	}
	for {
		if p == nil {
			break
		}
	}
}

func TestOtherSkip(t *testing.T) {
	skipper := struct{ Skip func() }{}
	if err := try(); err != nil {
		skipper.Skip()
	}
}

func TestBreakInsideSelect(t *testing.T) {
	for i := 0; i < 3; i++ {
		var err error
		select {
		default:
			if err == nil {
				break
			}
		}
	}
}

func TestBreakNamesAnotherLoop(t *testing.T) {
outer:
	for range 2 {
		for range 2 {
			var err error
			if err == nil {
				break outer
			}
		}
	}
}
