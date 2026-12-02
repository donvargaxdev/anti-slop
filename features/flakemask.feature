@phase-1
Feature: Flake masking
  anti-slop flakemask <pattern>... reports, in _test.go files, a loop that retries until a
  call succeeds and a skip keyed on an error. Each finding occupies one line on stdout and
  the command exits 0.

  @wip @ID-FLAKEMASK-01 @flakemask-rule @binary-only
  Scenario: flakemask reports a retry loop and a skip keyed on an error and exits 0
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p_test.go" holds:
      """
      package p

      import "testing"

      func try() error { return nil }

      func TestRetry(t *testing.T) {
      	for i := 0; i < 3; i++ {
      		if err := try(); err == nil {
      			break
      		}
      	}
      }

      func TestSkip(t *testing.T) {
      	if err := try(); err != nil {
      		t.Skip("flaky")
      	}
      }
      """
    When anti-slop runs with "flakemask ./..."
    Then its standard output lists "p_test.go:8:2: flakemask: loop retries until a call succeeds"
    And its standard output lists "p_test.go:17:3: flakemask: Skip is keyed on an error"
    And it exits with code 0
    And its error output is empty

  @wip @ID-FLAKEMASK-02 @flakemask-rule @binary-only
  Scenario: flakemask leaves a loop that stops at the first failure, other skips and non-test files
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p_test.go" holds:
      """
      package p

      import "testing"

      func TestStops(t *testing.T) {
      	for i := 0; i < 3; i++ {
      		if err := try(); err != nil {
      			t.Fatal(err)
      		}
      	}
      	if testing.Short() {
      		t.Skip("short")
      	}
      }
      """
    And the file "p.go" holds:
      """
      package p

      func try() error { return nil }

      func retry() {
      	for {
      		if err := try(); err == nil {
      			break
      		}
      	}
      }
      """
    When anti-slop runs with "flakemask ./..."
    Then it exits with code 0
    And its standard output is empty
    And its error output is empty

  @wip @ID-FLAKEMASK-03 @flakemask-rule
  Scenario: flakemask rejects a pattern that go list would take for a flag
    When anti-slop runs with "flakemask -- -x"
    Then it exits with code 80
    And its error output says "-x"

  @wip @ID-FLAKEMASK-04 @flakemask-rule @binary-only
  Scenario: flakemask reports when packages cannot be loaded
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    When anti-slop runs with "flakemask ./nothing/..."
    Then its error output says "anti-slop: the packages cannot be loaded"
    And it exits with code 82
    And its standard output is empty
