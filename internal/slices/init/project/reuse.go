package project

import (
	_ "embed"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

// reuseKey is the mise backend that installs the reuse tool from PyPI with uv. Init ships the
// uv lock beside the pin, as it ships the npm tools' locks: mise installs the exact graph the
// lock holds, whatever PyPI has published since.
const reuseKey = "pipx:reuse"

const reuseVersion = "6.3.0"

// reuseFolder is the folder under .mise/locks/ that holds the uv lock of the reuse pin, and
// reuseDigest the digest the entry of mise.lock pins it by: the SHA-256 of templates/reuse/uv.lock.
const (
	reuseFolder = ".mise/locks/pipx-reuse/" + reuseVersion
	reuseDigest = "sha256:70240d9e8e7237cbb1d363b24bab620a53fa98a2eb6b11fe5b85e69330fcd3c0"
)

// uvLock is where mise finds the uv lock of a tool, and the digest the lock entry gives it.
type uvLock struct{ folder, digest string }

// uvLocks are the tools whose entry in mise.lock pins a uv lock that init ships.
var uvLocks = map[string]uvLock{reuseKey: {reuseFolder, reuseDigest}}

//go:embed templates/reuse/pyproject.toml
var reuseProject []byte

//go:embed templates/reuse/uv.lock
var reuseGraph []byte

// reuseStarter is the REUSE.toml of a project that has none: version 1 and a commented example,
// with no annotation. Init does not know who owns the project's files or under which licence,
// and an annotation of "**" would give a copied file with no header the project's own licence,
// so the project lists its own paths.
//
//go:embed templates/reuse/starter.toml
var reuseStarter []byte

const reuseFile = "REUSE.toml"

// reuseTasks are the two one-line mise tasks. The lint reports and does not fail while a
// repository adopts REUSE: reuse lint exits 1 when files lack their information and any
// other code is a failure of the tool, which the task still reports. The attribution list is
// printed, so init writes no file the project then has to annotate or keep.
const reuseTasks = "\n[tasks.reuse]\n" +
	"description = \"Report the files that lack copyright and licence information (REUSE)\"\n" +
	"run = \"reuse lint || test $? -eq 1\"\n" +
	"\n[tasks.attribution]\n" +
	"description = \"Print the attribution list of the repository as an SPDX document\"\n" +
	"run = \"reuse spdx\"\n"

func init() {
	registerStarter(reuseFile)
	register(check{name: "attribution", doc: "attribution.md", plan: func(port.Stacks) *contribution {
		return &contribution{
			tools: []tool{{key: reuseKey, version: reuseVersion}},
			files: map[string][]byte{
				reuseFile:                       reuseStarter,
				reuseFolder + "/pyproject.toml": reuseProject,
				reuseFolder + "/uv.lock":        reuseGraph,
			},
			tasks: reuseTasks,
		}
	}})
}
