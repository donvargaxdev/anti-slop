@phase-1
Feature: Wall-clock polling in tests
  anti-slop clockpoll <pattern>... reports loops in _test.go files whose condition
  reads time.Now, time.Since or time.Until, or that wait on a time.After deadline.
  Each finding occupies one line on stdout and the command exits 0.

  @wip @ID-CLOCKPOLL-01 @clockpoll-rule @binary-only
  Scenario: clockpoll reports a test loop that polls the wall clock and exits 0
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p_test.go" holds:
      """
      package p

      import (
      	"testing"
      	"time"
      )

      func TestWait(t *testing.T) {
      	start := time.Now()
      	for time.Since(start) < time.Second {
      	}
      }
      """
    When anti-slop runs with "clockpoll ./..."
    Then it exits with code 0
    And its standard output lists "p_test.go:10:2: clockpoll: loop condition polls the wall clock with time.Since"
    And its error output is empty

  @wip @ID-CLOCKPOLL-02 @clockpoll-rule @binary-only
  Scenario: clockpoll leaves the same loop outside a test file and counted loops
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p.go" holds:
      """
      package p

      import "time"

      func Wait(deadline time.Time) {
      	for time.Now().Before(deadline) {
      	}
      }
      """
    And the file "p_test.go" holds:
      """
      package p

      import "testing"

      func TestCount(t *testing.T) {
      	for i := 0; i < 3; i++ {
      	}
      }
      """
    When anti-slop runs with "clockpoll ./..."
    Then it exits with code 0
    And its standard output is empty
    And its error output is empty
