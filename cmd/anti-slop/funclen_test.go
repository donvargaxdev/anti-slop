package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestFunctionLengthFixtures(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	const fixtures = "internal/rules/funclen/testdata/src/"
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"catch", []string{
			"assignment_test.go:5:1: funclen: function body is 82 lines; limit is 70",
			"catch.go:3:1: funclen: function body is 71 lines; limit is 70",
			"catch.go:77:1: funclen: function body is 72 lines; limit is 70",
			"catch.go:154:16: funclen: function body is 71 lines; limit is 70",
			"conditional_loop_test.go:3:1: funclen: function body is 82 lines; limit is 70",
			"ordinary_test.go:5:1: funclen: function body is 95 lines; limit is 70",
		}},
		{"leave", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := []string{"funclen", "./" + fixtures + tc.name + "/..."}
			code := run(t.Context(), args, &stdout, &stderr, diskAdapters())
			var want strings.Builder
			for _, line := range tc.want {
				want.WriteString(filepath.FromSlash(fixtures+tc.name+"/") + line + "\n")
			}
			if code != 0 || stderr.Len() != 0 || stdout.String() != want.String() {
				t.Errorf("funclen exited %d, stdout %q, stderr %q; want exit 0, stdout %q and empty stderr",
					code, stdout.String(), stderr.String(), want.String())
			}
		})
	}
}
