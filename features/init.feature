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

  @init @ID-INIT-05
  Scenario: Declare the role of a Go package directory
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles cmd=. --roles slices:main=."
    Then it exits with code 0
    And its standard output lists ".: role cmd, slice main"

  @init @ID-INIT-06
  Scenario: Refuse a role declaration that names no known role
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --json --roles layers=internal/**"
    Then it exits with code 80
    And its JSON output names the problem "init.roles"

  @init @ID-INIT-07
  Scenario: Refuse role declarations in a project without Go source
    Given the file "README.md" contains "# Notes"
    When anti-slop runs with "init --json --roles cmd=app"
    Then it exits with code 80
    And its JSON output names the problem "init.roles"

  @init @ID-INIT-08
  Scenario: Write import rules for the declared roles of a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles slices:main=."
    Then it exits with code 0
    And its standard output says "Import rules: .anti-slop/go-arch-lint.yml"

  @init @ID-INIT-09
  Scenario: Write no import rules for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles slices:main=."
    Then it exits with code 0
    And its standard output lists ".: role slices, slice main"
    And its standard output does not say "Import rules"
    When anti-slop runs with "init --json --roles slices:main=."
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

  @init @ID-INIT-11
  Scenario: Write coverage floors for the declared roles of a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles slices:main=."
    Then it exits with code 0
    And its standard output says "Coverage floors: .testcoverage.yml holds each package of a declared role to its own floor of 80%"

  @init @ID-INIT-12
  Scenario: Write no coverage floors for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles slices:main=."
    Then it exits with code 0
    And its standard output does not say "Coverage floors"
    When anti-slop runs with "init --json --roles slices:main=."
    Then it exits with code 0
    And its JSON output reports the roles flag "floors" as false

  @init @ID-INIT-13
  Scenario: Keep the coverage floors report-only until roles are declared
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "declared" as false
    And its JSON output reports the roles flag "floors" as false

  @init @ID-INIT-14
  Scenario: Wire the pinned vulnerability check into a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "Vulnerability check: the lint task runs the pinned govulncheck with the Go toolchain go.mod names."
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

  @wip @init @ID-INIT-16
  Scenario: Wire the pinned licence notices task into a Go module
    Given the file "go.mod" contains "module example.invalid/m"
    And the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "Licence notices: mise run notices saves the licences of the dependencies to third_party/licenses."
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "notices" as true

  @wip @init @ID-INIT-17
  Scenario: Write no licence notices task for a Go project without a module
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output does not say "Licence notices"
    When anti-slop runs with "init --json"
    Then it exits with code 0
    And its JSON output reports the roles flag "notices" as false
