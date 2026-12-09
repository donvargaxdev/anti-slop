//go:build !ignore
// +build !ignore

// Copyright 2026 The Authors. All rights reserved.
// Use of this source code is governed by the MIT license.

// Compile-first mechanics adapted from itos-container T-10, f6f339c (AGPL-3.0).
// Ownership/linked graph probes follow itos-cc's architecture-check design.
package leave

import _ "unsafe"

//go:noinline
func Directive() {}

//go:generate echo generated

//line leave.go:100
func Line() {}

//nolint:gosec // the argument is checked at its edge
func Nolint() {}

//nolint:gosec,revive // both name the same reason
func Several() {}

//sumtype:decl
type Failure interface{ failure() }

func Nothing() {}

// itos-cc mutation: 1 killed, 1 survived, 0 uncovered
// survived: line 1 `>` → `>=` in Nothing
// end itos-cc mutation

// decision: cancel-only (2026-11-20): a context carries cancellation only,
// never request values.
// said: "context is for cancellation"
// rejected: values on the context; a request struct
func Header() {}

// decision: said-wraps (2026-11-22): a said line may wrap.
// said: "the maintainer's words
// run on"
// rejected: one line
func WrappedSaid() {}

var Exception = 1 // decision: kong-fork (2026-11-22): keep the kong fork. no check: it waits on an upstream release.
