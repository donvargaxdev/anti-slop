package features

import (
	"strings"
	"testing"
)

const miseMarker = "# anti-slop init: managed by init, which updates it on a later run. Delete this line to make it yours."

// TestInitMergesIntoTheProjectsMise runs init twice over a mise.toml and a mise.lock the
// project added to between the runs: init's entries stay, marked, and the project's stay.
func TestInitMergesIntoTheProjectsMise(t *testing.T) {
	bin := rolesBinary(t)
	project := t.TempDir()
	writeProjectFile(t, project, "README.md", "# Notes\n")
	if run := runInit(t, bin, project); run.code != 0 {
		t.Fatalf("init exited %d: %s", run.code, run.stderr)
	}
	first := readProjectFile(t, project, "mise.toml")
	requireAll(t, "mise.toml", first, miseMarker+"\nmin_version", miseMarker+"\n[tasks.lint]")
	writeProjectFile(t, project, "mise.toml", first+"\n[tasks.test]\nrun = \"echo project test\"\n")
	lock := readProjectFile(t, project, "mise.lock")
	writeProjectFile(t, project, "mise.lock", lock+"\n[[tools.node]]\nversion = \"24.1.0\"\n")
	if run := runInit(t, bin, project); run.code != 0 {
		t.Fatalf("the second init exited %d: %s", run.code, run.stderr)
	}
	second := readProjectFile(t, project, "mise.toml")
	requireAll(t, "mise.toml", second, "[tasks.test]\nrun = \"echo project test\"\n", "[tasks.lint]")
	requireAll(t, "mise.lock", readProjectFile(t, project, "mise.lock"), "[[tools.node]]\nversion = \"24.1.0\"\n", "[[tools.\"github:reviewdog/reviewdog\"]]")
	if strings.Count(second, "[tasks.lint]") != 1 {
		t.Errorf("the second init repeated a task:\n%s", second)
	}
	if run := runInit(t, bin, project); run.code != 0 || readProjectFile(t, project, "mise.toml") != second {
		t.Errorf("a third init exited %d and changed mise.toml", run.code)
	}
}

// TestInitUpdatesWhatItWroteInMise has a later init take init's entries to the pins it
// holds now, drop the ones it no longer writes, and keep an entry whose marker is gone.
func TestInitUpdatesWhatItWroteInMise(t *testing.T) {
	bin := rolesBinary(t)
	project := t.TempDir()
	writeProjectFile(t, project, "README.md", "# Notes\n")
	writeProjectFile(t, project, "mise.toml", "[tools]\n"+miseMarker+"\n\"github:old/tool\" = \"1.0.0\"\n"+
		miseMarker+"\n\"github:vale-cli/vale\" = \"0.0.1\"\n\n"+miseMarker+"\n[tasks.old]\nrun = \"echo old\"\n\n"+
		"[tasks.lint]\nrun = \"echo project lint\"\n")
	run := runInit(t, bin, project)
	if run.code != 0 {
		t.Fatalf("init exited %d: %s", run.code, run.stderr)
	}
	got := readProjectFile(t, project, "mise.toml")
	requireAll(t, "mise.toml", got, `"github:vale-cli/vale" = "3.15.2"`, "run = \"echo project lint\"")
	for _, gone := range []string{"github:old/tool", "[tasks.old]", `"0.0.1"`} {
		if strings.Contains(got, gone) {
			t.Errorf("mise.toml still holds %q:\n%s", gone, got)
		}
	}
	requireAll(t, "stderr", run.stderr, "kept [tasks.lint] as the project has it")
}
