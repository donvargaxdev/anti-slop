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

  @wip @init @ID-INIT-04
  Scenario: Declare no role until the user does
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init"
    Then it exits with code 0
    And its standard output says "No roles are declared in anti-slop.yaml, so role-based rules only report."

  @wip @init @ID-INIT-05
  Scenario: Declare the role of a Go package directory
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --roles cmd=. --roles slices:main=."
    Then it exits with code 0
    And its standard output lists ".: role cmd, slice main"

  @wip @init @ID-INIT-06
  Scenario: Refuse a role declaration that names no known role
    Given the file "fixture.go" contains "package fixture"
    When anti-slop runs with "init --json --roles layers=internal/**"
    Then it exits with code 80
    And its JSON output names the problem "init.roles"

  @wip @init @ID-INIT-07
  Scenario: Refuse role declarations in a project without Go source
    Given the file "README.md" contains "# Notes"
    When anti-slop runs with "init --json --roles cmd=app"
    Then it exits with code 80
    And its JSON output names the problem "init.roles"
