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
