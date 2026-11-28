package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestCaseTableSyntax(t *testing.T) {
	const table = "[]int{\n0,\n1,\n}"
	const data = "[]int{\n0,\n// comment between cases\n\n1,\n}"
	const labeledLoop = "each:\nfor _, v := range cases {\nif v == n {\ncontinue each\n}\n}\n"
	longCases := "[]int{\n" + strings.Repeat("0,\n", 71) + "}"
	for _, tc := range []struct {
		name string
		body string
		want int
	}{
		{"inline boundary", strings.Repeat("_ = n\n", 65) +
			"for _, v := range " + table + " {\n_ = v\n_ = n\n}\n", 0},
		{"inline loop body exceeds limit", strings.Repeat("_ = n\n", 66) +
			"for _, v := range " + table + " {\n_ = v\n_ = n\n}\n", 71},
		{"adjacent declaration boundary", strings.Repeat("_ = n\n", 65) +
			"cases := " + table + "\nfor _, v := range cases {\n_ = v\n}\n", 0},
		{"adjacent declaration exceeds limit", strings.Repeat("_ = n\n", 66) +
			"cases := " + table + "\nfor _, v := range cases {\n_ = v\n}\n", 71},
		{"adjacent labeled range boundary", strings.Repeat("_ = n\n", 62) +
			"cases := " + longCases + "\n" + labeledLoop, 0},
		{"adjacent labeled range exceeds limit", strings.Repeat("_ = n\n", 63) +
			"cases := " + longCases + "\n" + labeledLoop, 71},
		{"comment and blank lines between cases count", strings.Repeat("_ = n\n", 65) +
			"for _, v := range " + data + " {\n_ = v\n}\n", 71},
		{"opening brace line counts even with a case", strings.Repeat("_ = n\n", 67) +
			"for range []int{0,\n1,\n} {\n_ = n\n}\n", 71},
		{"closing brace line counts even with a case", strings.Repeat("_ = n\n", 67) +
			"for range []int{\n0,\n1} {\n_ = n\n}\n", 71},
		{"all lines of a multiline case are exempt", strings.Repeat("_ = n\n", 66) +
			"for range [][]int{\n{\n0,\n1,\n},\n} {\n_ = n\n}\n", 0},
		{"local alias counts", "cases := " + longCases + "\nalias := cases\nfor range alias {}\n", 75},
		{"alias of another variable counts", "other := []int{n}\ncases := " + longCases +
			"\nalias := other\nfor range alias {}\n_ = cases\n", 77},
		{"slice expression counts", "cases := " + longCases + "\nfor range cases[1:] {}\n", 74},
		{"full slice expression counts", "cases := " + longCases + "\nfor range cases[:] {}\n", 74},
		{"bounded slice expression counts", "cases := " + longCases + "\nfor range cases[:1] {}\n", 74},
		{"three-index slice expression counts", "cases := " + longCases + "\nfor range cases[:1:1] {}\n", 74},
		{"intervening setup", "cases := " + longCases + "\n_ = n\nfor range cases {}\n", 75},
		{"if initializer shadows the table", "cases := " + longCases +
			"\nif cases := []int{n}; n > 0 {\nfor range cases {}\n}\n_ = cases\n", 77},
		{"branch-local declaration counts", "cases := []int{n}\nif n > 0 {\ncases := " + longCases +
			"\nfor range cases[1:] {}\n}\nfor range cases {}\n", 78},
		{"assignment before a range", "var cases []int\ncases = " + longCases +
			"\nfor range cases {}\n", 75},
		{"multiple declared names", "cases, other := " + longCases +
			", n\nfor range cases {}\n_ = other\n", 75},
		{"range of another variable counts", "other := []int{n}\ncases := " + longCases +
			"\nfor range other {}\n_ = cases\n", 76},
		{"assignment in a loop with an early exit", "var cases []int\n" +
			"for range n {\nif n > 1 { break }\ncases = " + longCases + "\n}\nfor range cases {}\n", 78},
		{"overwrite before an early exit counts", "cases := " + longCases +
			"\nfor {\ncases = nil\nif n > 0 { break }\n}\nfor range cases {}\n", 78},
		{"conditional loop with an early exit counts", "cases := " + longCases +
			"\nfor n > 0 {\nif n > 1 { break }\ncases = nil\nn--\n}\nfor range cases {}\n", 79},
		{"loop initializer overwrite counts", "cases := " + longCases +
			"\nfor cases = nil; ; {\nif n > 0 { break }\n}\nfor range cases {}\n", 77},
		{"guard initializer overwrite counts", "cases := " + longCases +
			"\nfor {\nif cases = nil; n > 0 { break }\n}\nfor range cases {}\n", 77},
		{"guard overwrite counts", "cases := " + longCases +
			"\nfor {\nif n > 0 { cases = nil; break }\n}\nfor range cases {}\n", 77},
		{"break to another loop counts", "outer: for {\ncases := " + longCases +
			"\nfor {\nif n > 0 { break outer }\n}\nfor range cases {}\n}\n", 79},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const header = "package example\nfunc test(n int) {\n"
			var want string
			if tc.want != 0 {
				want = fmt.Sprintf("cases_test.go:2:1: funclen: function body is %d lines; limit is 70\n", tc.want)
			}
			assertFunctionLengthOutput(t, "cases_test.go", header+tc.body+"}\n", want)
		})
	}
}

func TestFunctionLengthCountsTableBeforeLoopWithEarlyExit(t *testing.T) {
	const header = "package example\nfunc test(n int) {\n"
	table := "cases := []int{\n" + strings.Repeat("0,\n", 71) + "}\n"
	const loops = "for {\nif n > 0 { break }\ncases = nil\n}\nfor range cases {}\n"
	const want = "cases_test.go:2:1: funclen: function body is 78 lines; limit is 70\n"
	assertFunctionLengthOutput(t, "cases_test.go", header+table+loops+"}\n", want)
}

func TestLabeledCaseRangeCountsLabelAndAssertions(t *testing.T) {
	const header = "package example\nfunc test(n int) {\n"
	literal := "[]int{\n" + strings.Repeat("0,\n", 71) + "}"
	loop := "each:\nfor _, value := range " + literal + " {\nif value == n {\ncontinue each\n}\n}\n"
	t.Run("70 counted lines", func(t *testing.T) {
		source := header + strings.Repeat("_ = n\n", 63) + loop + "}\n"
		assertFunctionLengthOutput(t, "cases_test.go", source, "")
	})
	t.Run("71 counted lines", func(t *testing.T) {
		source := header + strings.Repeat("_ = n\n", 64) + loop + "}\n"
		const want = "cases_test.go:2:1: funclen: function body is 71 lines; limit is 70\n"
		assertFunctionLengthOutput(t, "cases_test.go", source, want)
	})
}

func TestConditionalCaseTableSyntax(t *testing.T) {
	const header = "package example\nfunc test(n int) {\n"
	const loop = "for _, value := range cases {\nif value != n {\n_ = value\n}\n}\n"
	table := "[]int{\n" + strings.Repeat("0,\n", 71) + "}\n"
	for _, tc := range []struct {
		name string
		body string
		fill int
	}{
		{"range in if", "cases := " + table + "if n > 0 {\n" + loop + "}\n", 61},
		{"range in else", "cases := " + table + "if n > 0 {\n} else {\n" + loop + "}\n", 60},
		{"range in nested for", "cases := " + table + "if n > 0 {\nfor n > 0 {\n" +
			loop + "n--\n}\n}\n", 58},
		{"assignment in if", "var cases []int\nif n > 0 {\ncases = " + table + "}\n" + loop, 60},
		{"assignments in both branches", "var cases []int\nif n > 0 {\ncases = " + table +
			"} else {\ncases = " + table + "}\n" + loop, 57},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := header + strings.Repeat("_ = n\n", tc.fill)
			assertFunctionLengthOutput(t, "cases_test.go", source+tc.body+"}\n", "")
			const want = "cases_test.go:2:1: funclen: function body is 71 lines; limit is 70\n"
			assertFunctionLengthOutput(t, "cases_test.go", source+"_ = n\n"+tc.body+"}\n", want)
		})
	}
}

func TestSubtestRangesOverEnclosingCaseTable(t *testing.T) {
	const header = "package example\nimport \"testing\"\nfunc TestCases(t *testing.T) {\n"
	table := "cases := []int{\n" + strings.Repeat("0,\n", 71) + "}\n"
	const subtest = "t.Run(\"cases\", func(t *testing.T) {\nfor _, value := range cases {\n" +
		"if value < 0 {\nt.Fatal(value)\n}\n}\n})\n"
	source := header + strings.Repeat("_ = t\n", 61) + table + subtest
	assertFunctionLengthOutput(t, "cases_test.go", source+"}\n", "")
	const want = "cases_test.go:3:1: funclen: function body is 71 lines; limit is 70\n"
	assertFunctionLengthOutput(t, "cases_test.go", source+"_ = t\n}\n", want)
}

func TestNestedCaseTableSyntax(t *testing.T) {
	const header = "package example\nfunc test(n int) {\n"
	literal := "[]int{\n" + strings.Repeat("0,\n", 71) + "}\n"
	for _, tc := range []struct {
		name   string
		prefix string
		suffix string
	}{
		{"callback", "_ = func() {\n", "}\n"},
		{"switch clause", "switch n {\ncase 0:\n", "}\n"},
		{"select clause", "select {\ndefault:\n", "}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const loop = "for _, value := range cases {\n_ = value\n}\n"
			source := header + tc.prefix + "cases := " + literal + loop + tc.suffix + "}\n"
			assertFunctionLengthOutput(t, "cases_test.go", source, "")
		})
	}
}

func TestFunctionLengthCountsIndirectSubtestTables(t *testing.T) {
	const header = `package example

type runner struct{}

func (runner) Run(_ string, callback func([]int), args ...int) { callback(args) }
func (runner) Visit(name string, callback func([]int)) { runner{}.Run(name, callback) }
func runCases(name string, callback func([]int)) { runner{}.Run(name, callback) }
func visit([]int) {}

func test(r runner, ready <-chan struct{}) {
`
	const callback = "func(values []int) { for range cases {} }"
	table := "cases := []int{\n" + strings.Repeat("0,\n", 71) + "}\n"
	const want = "cases_test.go:10:1: funclen: function body is 75 lines; limit is 70\n"
	for _, tc := range []struct {
		name string
		stmt string
	}{
		{"channel receive", "<-ready"},
		{"extra argument", `r.Run("cases", ` + callback + ", 0)"},
		{"plain call", `runCases("cases", ` + callback + ")"},
		{"different method", `r.Visit("cases", ` + callback + ")"},
		{"named callback", `r.Run("cases", visit)`},
		{"shadowing parameter", `r.Run("cases", func(cases []int) { for range cases {} })`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := header + table + tc.stmt + "\n_ = cases\n}\n"
			assertFunctionLengthOutput(t, "cases_test.go", source, want)
		})
	}
}

func TestFunctionLengthCountsTableAssignedToIndexedTarget(t *testing.T) {
	source := "package example\nfunc test(n int) {\ncases := [][]int{{n}}\nif n > 0 {\n" +
		"cases[0] = []int{\n" + strings.Repeat("0,\n", 71) + "}\n}\nfor range cases[0] {}\n}\n"
	const want = "cases_test.go:2:1: funclen: function body is 77 lines; limit is 70\n"
	assertFunctionLengthOutput(t, "cases_test.go", source, want)
}
