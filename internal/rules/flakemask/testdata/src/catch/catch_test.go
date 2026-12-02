package catch

import (
	"errors"
	"testing"
)

func try() error { return errors.New("flaky") }

func TestRetryLoop(t *testing.T) {
	for i := 0; i < 3; i++ {
		if err := try(); err == nil {
			break
		}
	}
}

func TestRetryReturn(t *testing.T) {
	for {
		err := try()
		if err == nil {
			return
		}
	}
}

func TestRetryRange(t *testing.T) {
	for range 3 {
		if err := try(); nil == err {
			break
		}
	}
}

func TestRetryLabel(t *testing.T) {
attempts:
	for i := 0; i < 3; i++ {
		select {
		default:
			if err := try(); err == nil && i > 0 {
				break attempts
			}
		}
	}
}

func TestSkipOnError(t *testing.T) {
	if err := try(); err != nil {
		t.Skip("flaky")
	}
}

func TestSkipfOnSuccessBranch(t *testing.T) {
	err := try()
	if err == nil {
		t.Log("ok")
	} else {
		t.Skipf("failed: %v", err)
	}
}

func TestSkipNowInNestedIf(t *testing.T) {
	err := try()
	if t != nil {
		if err != nil || t == nil {
			t.SkipNow()
		}
	}
}

func BenchmarkSkip(b *testing.B) {
	if err := try(); err != nil {
		b.Skip("flaky")
	}
}
