package leave

import (
	"testing"
	"time"
)

func ready() bool { return false }

func TestCounter(t *testing.T) {
	for i := 0; i < 3; i++ {
		time.Sleep(time.Millisecond)
	}
}

func TestRange(t *testing.T) {
	for range 3 {
		_ = time.Now()
	}
	for _, d := range []time.Duration{time.Second} {
		_ = time.Now().Add(d)
	}
}

func TestReadOutsideCondition(t *testing.T) {
	start := time.Now()
	for !ready() {
		_ = time.Since(start)
		break
	}
}

func TestCounterWithTimeout(t *testing.T) {
	for i := 0; i < 3; i++ {
		select {
		case <-time.After(time.Second):
		default:
		}
	}
}

func TestLiteralInCondition(t *testing.T) {
	for func() bool { return time.Now().IsZero() }() {
		break
	}
}

func TestMethodAfter(t *testing.T) {
	start := time.Time{}
	for start.After(time.Time{}) {
		break
	}
}

func TestAfterOutsideLoop(t *testing.T) {
	select {
	case <-time.After(time.Second):
	default:
	}
	for range 3 {
	}
}

func TestOtherChannel(t *testing.T) {
	done := make(chan struct{})
	for {
		select {
		case <-done:
			return
		}
	}
}

func TestAfterInNestedRange(t *testing.T) {
	for !ready() {
		for range 3 {
			select {
			case <-time.After(time.Second):
			default:
			}
		}
		break
	}
}
