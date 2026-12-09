Feature: Initialize lint configuration
  anti-slop init chooses linters from the source files in the current directory.

  @init @ID-INIT-01
  Scenario: Initialize a project containing only a Go test file
    Given the file "fixture_test.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "Lint configuration is ready"

  @init @ID-INIT-02
  Scenario: Refuse a project with only unsupported source files
    Given the file "main.js" contains "export {}"
    And the file "Makefile" contains "all:"
    When anti-slop runs with "init --json"
    Then it exits with code 82
    And its JSON output names the problem "init.unsupported"

  @init @ID-INIT-03
  Scenario: Refuse to replace a project's Reviewdog configuration
    Given the file "fixture.go" contains "package fixture"
    And the file ".reviewdog.yml" contains "runner: {}"
    When anti-slop runs with "init --json"
    Then it exits with code 82
    And its JSON output names the problem "init.configuration"

  @init @ID-INIT-04
  Scenario: Declare no role until the user does
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "No roles are declared in anti-slop.yaml, so role-based rules only report."

  @wip @init @ID-INIT-05
  Scenario: Declare the role of a Go package directory
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles entry=. --roles features:main=."
    Then it exits with code 0
    And its standard output lists ".: role entry, slice main"

  @init @ID-INIT-06
  Scenario: Refuse a role declaration that names no known role
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --json --roles layers=internal/**"
    Then it exits with code 80
    And its JSON output names the problem "init.roles"

  @wip @init @ID-INIT-07
  Scenario: Refuse role declarations in a project without Go source
    Given the file "README.md" contains "# Notes"
    When anti-slop runs with "init --json --roles entry=app"
    Then it exits with code 80
    And its JSON output names the problem "init.roles"

  @wip @init @ID-INIT-08
  Scenario: Write import rules for the declared roles of a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles features:main=."
    Then it exits with code 0
    And its standard output says "Import rules: .anti-slop/go-arch-lint.yml"

  @wip @init @ID-INIT-09
  Scenario: Write no import rules for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles features:main=."
    Then it exits with code 0
    And its standard output lists ".: role features, slice main"
    And its standard output does not say "Import rules"
    When anti-slop runs with "init --json --roles features:main=."
    Then it exits with code 0
    And its JSON output reports the roles flag "declared" as true
    And its JSON output reports the roles flag "imports" as false

  @init @ID-INIT-10
  Scenario: Keep the import rules report-only until roles are declared
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "No roles are declared in anti-slop.yaml, so role-based rules only report."
    And its standard output does not say "Import rules"
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "declared" as false
    And its JSON output reports the roles flag "imports" as false

  @wip @init @ID-INIT-11
  Scenario: Write the coverage floors task for a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles features:main=."
    Then it exits with code 0
    And its standard output says "Coverage: mise run coverage holds each package under a floor in itos-cc.yaml to it and prints the others."

  @wip @init @ID-INIT-12
  Scenario: Write no coverage task for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles features:main=."
    Then it exits with code 0
    And its standard output does not say "Coverage:"
    When anti-slop runs with "init --json --roles features:main=."
    Then it exits with code 0
    And its JSON output reports the roles flag "coverage" as false

  @init @ID-INIT-13
  Scenario: Write the coverage task whatever roles are declared
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "declared" as false
    And its JSON output reports the roles flag "coverage" as true

  @init @ID-INIT-14
  Scenario: Wire the pinned vulnerability check into a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "Vulnerability check: the lint task runs the pinned govulncheck over every package."
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "vulncheck" as true
  @init @ID-INIT-15
  Scenario: Write no vulnerability check for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output does not say "Vulnerability check"
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "vulncheck" as false

  @init @ID-INIT-16
  Scenario: Wire the pinned licence notices task into a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "Licence notices: mise run notices saves the licences of the dependencies to third_party/licenses."
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "notices" as true

  @init @ID-INIT-17
  Scenario: Write no licence notices task for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output does not say "Licence notices"
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "notices" as false

  # A project that ran init with one release runs it again after upgrading: a file that still
  # begins with init's header is init's own, and a later init replaces it.
  @init @ID-INIT-18
  Scenario: Replace a file that still begins with init's header
    Given the file "fixture.go" contains "package fixture"
    And the file ".reviewdog.yml" holds:
      """
      # Written by anti-slop init. Delete this line to make the file yours.
      runner: {}
      """
    When anti-slop runs with "init"
    Then it exits with code 0

  @init @ID-INIT-19
  Scenario: Refuse a file with no header and say how to have init write it again
    Given the file "fixture.go" contains "package fixture"
    And the file ".reviewdog.yml" contains "runner: {}"
    When anti-slop runs with "init"
    Then it exits with code 82
    And its error output says ".reviewdog.yml already exists and differs from the generated file"
    And its error output says "A file from a release before headers can be deleted so init writes it again"
    And its error output does not say ".."
