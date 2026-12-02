package features

import (
	"strings"
	"testing"
)

const (
	// sourceDependency is a module whose licence makes go-licenses save its whole source.
	sourceDependency = "example.invalid/copyleft"
	sourceLicense    = "Copyleft Fixture Licence, version 1.\n"
	sourceNested     = "A licence of a folder inside the copied source.\n"
	sourceCode       = "func Secret() string { return \"source that is not a notice\" }"
)

func TestInitGoLicenceNoticesKeepToLicenceFilesOfCopiedSource(t *testing.T) {
	bin := rolesBinary(t)
	world := newNoticeWorldWith(t, map[string]map[string]string{sourceDependency: {
		"go.mod":            "module " + sourceDependency + "\n\ngo 1.27\n",
		"COPYLEFT":          "marks the stand-in's saving of the whole source\n",
		"LICENSE":           sourceLicense,
		"c.go":              "package copyleft\n\n" + sourceCode + "\n",
		"inner/LICENSE.txt": sourceNested,
		"inner/i.go":        "package inner\n",
	}})
	main := "package main\n\nimport (\n\t\"" + noticeDependency + "\"\n\t\"" + sourceDependency + "\"\n)\n\n" +
		"func main() { _ = licensed.Name(); _ = copyleft.Secret() }\n"
	gomod := "module " + noticeModule + "\n\ngo 1.27\n\nrequire (\n\t" + noticeDependency + " v1.0.0\n\t" + sourceDependency + " v1.0.0\n)\n"
	project := world.project(t, map[string]string{"main.go": main, "go.mod": gomod})
	initRoles(t, bin, project)
	if run := world.notices(t, project, world.scriptFor(t, project)); run.code != 0 {
		t.Fatalf("the notices command exited %d:\n%s%s", run.code, run.stdout, run.stderr)
	}
	notices := readProjectFile(t, project, "THIRD_PARTY_NOTICES.md")
	requireAll(t, "THIRD_PARTY_NOTICES.md", notices, "## "+noticeDependency+"\n", noticeLicense, "## "+sourceDependency+"\n", sourceLicense)
	for _, unwanted := range []string{sourceCode, "package copyleft", sourceNested, "## " + sourceDependency + "/inner", "go 1.27"} {
		if strings.Contains(notices, unwanted) {
			t.Errorf("the notices hold %q of the copied source:\n%s", unwanted, notices)
		}
	}
}

func TestInitGoLicenceNoticesFindTheirMarkersInAFileWithCRLFLines(t *testing.T) {
	bin := rolesBinary(t)
	world := newNoticeWorld(t)
	project := world.project(t, map[string]string{"THIRD_PARTY_NOTICES.md": "# Notices\r\n\r\n" + noticeHandWritten + "\r\n"})
	initRoles(t, bin, project)
	script := world.scriptFor(t, project)
	if run := world.notices(t, project, script); run.code != 0 {
		t.Fatalf("the notices command exited %d:\n%s%s", run.code, run.stdout, run.stderr)
	}
	crlf := strings.ReplaceAll(readProjectFile(t, project, "THIRD_PARTY_NOTICES.md"), "\n", "\r\n")
	crlf = strings.ReplaceAll(crlf, "\r\r\n", "\r\n")
	writeProjectFile(t, project, "THIRD_PARTY_NOTICES.md", crlf)
	run := world.notices(t, project, script)
	got := readProjectFile(t, project, "THIRD_PARTY_NOTICES.md")
	if run.code != 0 || strings.Count(got, "<!-- anti-slop notices: begin.") != 1 || strings.Count(got, "<!-- anti-slop notices: end -->") != 1 {
		t.Errorf("a run over CRLF lines exited %d and gave a file without one block:\n%s%s", run.code, run.stderr, got)
	}
	if !strings.HasPrefix(got, "# Notices\r\n\r\n"+noticeHandWritten+"\r\n") {
		t.Errorf("the attribution before the block changed:\n%q", got)
	}
}
