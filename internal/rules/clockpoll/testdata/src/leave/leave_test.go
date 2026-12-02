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

func pair() (chan time.Time, bool) { return nil, false }

func TestMultiValueAssignment(t *testing.T) {
	deadline, ok := pair()
	var again, more = pair()
	_, _ = again, more
	for ok {
		select {
		case <-deadline:
		default:
		}
		break
	}
	for {
		select {
		case <-deadline:
			return
		}
	}
}

type holder struct{ channel <-chan time.Time }

func TestAfterStoredInField(t *testing.T) {
	var h holder
	h.channel = time.After(time.Second)
	for {
		select {
		case <-h.channel:
			return
		}
	}
}

func TestAliasOfChannel(t *testing.T) {
	done := make(chan time.Time)
	alias := done
	var other = done
	for {
		select {
		case <-alias:
			return
		case <-other:
			return
		}
	}
}

func TestOtherTimeFunctions(t *testing.T) {
	for {
		select {
		case <-time.Tick(time.Second):
			return
		}
	}
}

func TestSendCase(t *testing.T) {
	out := make(chan int, 1)
	for {
		select {
		case out <- 1:
			return
		}
	}
}

func TestParenthesizedConditionWithoutClock(t *testing.T) {
	for ready() {
		break
	}
}
