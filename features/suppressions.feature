Feature: Suppressions of the import rules
  anti-slop suppressions <pattern>... reports the //nolint comments that switch off an import
  rule: one that names depguard and one that names no linter. Each finding occupies one line
  on stdout and the command exits 0.

  @wip @ID-SUPPRESSIONS-01 @binary-only
  Scenario: suppressions reports a depguard suppression and a blanket nolint
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p.go" holds:
      """
      package p

      func f() {
          _ = 1 //nolint:depguard // the reason
          _ = 2 //nolint
      }
      """
    When anti-slop runs with "suppressions ./..."
    Then it exits with code 0
    And its standard output lists "p.go:4:11: suppressions: //nolint:depguard suppresses the import rules: change the import or the declared roles instead"
    And its standard output lists "p.go:5:11: suppressions: a //nolint with no linter named suppresses every rule, the import rules included: name the linter"
    And its error output is empty

  @wip @ID-SUPPRESSIONS-02 @binary-only
  Scenario: suppressions leaves the suppressions of other linters alone
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p.go" holds:
      """
      package p

      func f() {
          _ = 1 //nolint:gosec // the argument is checked at its edge
      }
      """
    When anti-slop runs with "suppressions ./..."
    Then it exits with code 0
    And its standard output is empty
    And its error output is empty

  @wip @ID-SUPPRESSIONS-03
  Scenario: suppressions refuses package patterns that look like flags
    When anti-slop runs with "suppressions -- -x"
    Then it exits with code 80
    And its error output says "-x"

  @wip @ID-SUPPRESSIONS-04 @binary-only
  Scenario: suppressions reports when no packages can be loaded
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    When anti-slop runs with "suppressions ./nothing/..."
    Then it exits with code 82
    And its standard output is empty
    And its error output says "anti-slop: the packages cannot be loaded"
