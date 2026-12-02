package catch

import (
	"testing"
	"time"
)

func ready() bool { return false }

func TestNow(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !ready() { // want `loop condition polls the wall clock with time.Now`
		time.Sleep(time.Millisecond)
	}
}

func TestSince(t *testing.T) {
	start := time.Now()
	for time.Since(start) < time.Second { // want `loop condition polls the wall clock with time.Since`
		time.Sleep(time.Millisecond)
	}
}

func TestUntil(t *testing.T) {
	deadline := time.Now().Add(time.Second)
	for !ready() && time.Until(deadline) > 0 { // want `loop condition polls the wall clock with time.Until`
	}
}

func TestAfterCall(t *testing.T) {
	for { // want `loop waits on a time.After deadline`
		select {
		case <-time.After(time.Second):
			return
		default:
		}
	}
}

func TestAfterVariable(t *testing.T) {
	timeout := time.After(time.Second)
	for !ready() { // want `loop waits on a time.After deadline`
		select {
		case <-timeout:
			t.Fatal("timed out")
		default:
		}
	}
}

func TestNested(t *testing.T) {
	for i := range 3 {
		_ = i
		for { // want `loop waits on a time.After deadline`
			select {
			case <-time.After(time.Second):
				return
			}
		}
	}
}

var packageTimeout = time.After(time.Second)

func TestAfterPackageVariable(t *testing.T) {
	for { // want `loop waits on a time.After deadline`
		select {
		case <-packageTimeout:
			return
		}
	}
}

func TestAfterReceivedValue(t *testing.T) {
	timeout := time.After(time.Second)
	for { // want `loop waits on a time.After deadline`
		select {
		case at := <-timeout:
			_ = at
			return
		}
	}
}

func TestAfterParenthesized(t *testing.T) {
	for { // want `loop waits on a time.After deadline`
		select {
		case <-(time.After(time.Second)):
			return
		}
	}
}

func TestAfterBesideOtherCases(t *testing.T) {
	done := make(chan struct{})
	for { // want `loop waits on a time.After deadline`
		select {
		case <-done:
		case <-time.After(time.Second):
			return
		}
	}
}
