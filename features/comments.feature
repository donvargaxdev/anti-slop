@phase-1
Feature: Comments
  What a person observes from anti-slop comments <pattern>...: a Go comment may only be
  one a tool reads. Code explains itself and tests carry the why, so a doc comment and a
  comment that says why are findings alike. The comments a tool reads are left alone: the
  //go: and //line directives, //nolint:<linter> with a reason after it, a license header, a
  generated-file marker and a mutation annotation. Source attribution notices, cgo
  preambles, cgo export directives, gochecksumtype declarations and example output
  directives are also preserved. A decision header (decision: <slug> (<date>): ..., then a
  said: "..." line and a rejected: ... line) and a one-line decision comment ending in
  no check: <why> are read too; one with neither form is a finding that names what is missing.
  Findings use physical source positions.
  Each finding is one line on stdout,
  path:line:col: comments: <reason>. The command only reports: it exits 0 with findings and
  with none. Its patterns are read as go list reads them, so a pattern that matches no
  package exits 82, and one go list would take for a flag exits 80. The command loads
  packages through the go tool and the disk, so only the binary holds these scenarios.

  @ID-COMMENTS-01 @comments-rule @binary-only
  Scenario: comments reports each comment no tool reads and exits 0
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p.go" holds:
      """
      package p

      //line remapped.go:100
      // F does a thing.
      func F() {}
      """
    When anti-slop runs with "comments ./..."
    Then it exits with code 0
    And its standard output says "p.go:4:1: comments: "
    And its standard output is one line

  @ID-COMMENTS-02 @comments-rule @binary-only
  Scenario: comments leaves the comments a tool reads and prints nothing
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p.go" holds:
      """
      //go:build !ignore
      // +build !ignore

      // Copyright 2026 The Authors.

      // Compile-first mechanics adapted from itos-container T-10, f6f339c (AGPL-3.0).
      // Ownership/linked graph probes follow itos-cc's architecture-check design.
      package p

      //go:noinline
      func F() {}

      //nolint:gosec // the argument is checked at its edge
      func G() {}

      //sumtype:decl
      type Failure interface { failure() }
      """
    And the file "p_test.go" holds:
      """
      package p

      import "fmt"

      func Example() {
          fmt.Println("hello")
          // Output:
          // hello
      }
      """
    When anti-slop runs with "comments ./..."
    Then it exits with code 0
    And its standard output is empty
    And its error output is empty

  @ID-COMMENTS-03 @comments-rule @binary-only
  Scenario: comments exits 82 for a pattern that matches no package
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    When anti-slop runs with "comments ./nothing/..."
    Then it exits with code 82
    And its standard output is empty
    And its error output says "anti-slop: the packages cannot be loaded"

  @ID-COMMENTS-04 @comments-rule
  Scenario: comments exits 80 for a pattern that go list would take for a flag
    When anti-slop runs with "comments -- -x"
    Then it exits with code 80
    And its error output says "-x"

  @ID-COMMENTS-05 @comments-rule
  Scenario: comments without a package is a usage failure
    When anti-slop runs with "comments"
    Then it exits with code 80
    And its error output says "comments needs"

  @ID-COMMENTS-06 @comments-rule @binary-only
  Scenario: comments leaves cgo export directives and reports adjacent Go documentation
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "p.go" holds:
      """
      //go:build cgo

      // Copyright 2026 The Authors.
      package p

      // #include <stdlib.h>
      import "C"

      // F is callable from C.
      //export F
      func F() {}
      """
    When anti-slop runs with "comments ./..." and the environment "CGO_ENABLED=1"
    Then it exits with code 0
    And its standard output says "p.go:9:1: comments: "
    And its standard output is one line
    And its error output is empty

  @wip @ID-COMMENTS-07 @comments-rule @binary-only
  Scenario: comments leaves a decision header and a decision comment that says why no check can enforce it
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "m.go" holds:
      """
      package m

      // decision: cancel-only (2026-11-20): a context carries cancellation only,
      // never request values.
      // said: "context is for cancellation"
      // rejected: values on the context; a request struct
      func F() {}

      var X = 1 // decision: kong-fork (2026-11-22): keep the kong fork. no check: it waits on an upstream release.
      """
    When anti-slop runs with "comments ./..."
    Then it exits with code 0
    And its standard output is empty
    And its error output is empty

  @wip @ID-COMMENTS-08 @comments-rule @binary-only
  Scenario: comments reports a decision comment that has neither form
    Given the file "go.mod" holds:
      """
      module example.test/m

      go 1.27
      """
    And the file "m.go" holds:
      """
      package m

      // decision: cancel-only (2026-11-20): a context carries cancellation only.
      // said: "context is for cancellation"
      func F() {}

      var X = 1 // decision: kong-fork (2026-11-22): keep the kong fork.

      // decision: a context carries cancellation only.
      func G() {}
      """
    When anti-slop runs with "comments ./..."
    Then it exits with code 0
    And its standard output says "m.go:3:1: comments: a decision header needs a rejected:"
    And its standard output says "m.go:4:1: comments: a decision header needs a rejected:"
    And its standard output says "m.go:7:11: comments: a decision comment at one line needs a no check:"
    And its standard output says "m.go:9:1: comments: a decision comment starts with decision:"
