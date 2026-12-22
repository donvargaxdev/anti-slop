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

// uv is the installer of reuse's lock. mise 2026.12 refuses to install a Python tool from a lock
// unless uv is a tool of the configuration, installed first, so init pins it beside reuse. The
// key is the aqua backend that mise's own "uv" resolves to: mise looks the dependency up by
// that name, which a github: key does not match. The assets carry no "v" in the release tag,
// so each names its whole URL.
var uv = tool{"aqua:astral-sh/uv", "0.13.6", "", []release{
	{"linux-x64", uvAsset("x86_64-unknown-linux-gnu.tar.gz"), "f29c3e94ffabd7e6f3ba521dba169a9b7ec12100bf3257087f0f24f6123f3645"},
	{"linux-arm64", uvAsset("aarch64-unknown-linux-gnu.tar.gz"), "229e194255c7958d86d56e8790d969a6f74736592133f0dfd0076f754c642c1d"},
	{"macos-x64", uvAsset("x86_64-apple-darwin.tar.gz"), "63ba17fdda55ad1a230d4b37fc6017ffa10c23688c83818bd3bfdf914c652a02"},
	{"macos-arm64", uvAsset("aarch64-apple-darwin.tar.gz"), "60fbd5c8a1ed681845eea28d9d622fcde03c51e91a43465b64a1e17db1ed3472"},
	{"windows-x64", uvAsset("x86_64-pc-windows-msvc.zip"), "a2a8820d5eea32f08ef467ef3b7f66883a9b076d5737a2fc2fbb5f458d1bb50f"},
}, nil}

func uvAsset(name string) string {
	return "https://github.com/astral-sh/uv/releases/download/0.13.6/uv-" + name
}

// reuseFolder is the folder under .mise/locks/ that holds the uv lock of the reuse pin, and
// reuseDigest the digest the entry of mise.lock pins it by: the SHA-256 of templates/reuse/uv.lock.
// reuseExtra is the extra of reuse that detects encodings with no system library; mise refuses
// a lock resolved with an extra the tool entry does not declare.
const (
	reuseExtra  = "charset-normalizer"
	reuseFolder = ".mise/locks/pipx-reuse/" + reuseVersion
	reuseDigest = "sha256:84d629facffaff2d06a152c30b464004024597fad47beeea4cde22dfbf933f41"
)

// uvLock is where mise finds the uv lock of a tool, the digest the lock entry gives it and the
// extra it was resolved with.
type uvLock struct{ folder, digest, extra string }

// uvLocks are the tools whose entry in mise.lock pins a uv lock that init ships.
var uvLocks = map[string]uvLock{reuseKey: {reuseFolder, reuseDigest, reuseExtra}}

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
			tools: []tool{uv, {key: reuseKey, version: reuseVersion}},
			files: map[string][]byte{
				reuseFile:                       reuseStarter,
				reuseFolder + "/pyproject.toml": reuseProject,
				reuseFolder + "/uv.lock":        reuseGraph,
			},
			tasks: reuseTasks,
		}
	}})
}
