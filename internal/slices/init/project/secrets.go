package project

import "github.com/donvargaxdev/anti-slop/internal/slices/init/port"

// gitleaks is the secret scanner, pinned like every other native tool: an exact version
// and the checksum of each release archive, the release's own (gitleaks_8.30.1_checksums.txt).
// Its version and sums match the ones tools/bin/pinned runs for this project's own scan.
var gitleaks = tool{"github:gitleaks/gitleaks", "8.30.1", "gitleaks/gitleaks", []release{
	{"linux-x64", "gitleaks_8.30.1_linux_x64.tar.gz", "551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb"},
	{"linux-arm64", "gitleaks_8.30.1_linux_arm64.tar.gz", "e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080"},
	{"macos-x64", "gitleaks_8.30.1_darwin_x64.tar.gz", "dfe101a4db2255fc85120ac7f3d25e4342c3c20cf749f2c20a18081af1952709"},
	{"macos-arm64", "gitleaks_8.30.1_darwin_arm64.tar.gz", "b40ab0ae55c505963e365f271a8d3846efbc170aa17f2607f13df610a9aeb6a5"},
	{"windows-x64", "gitleaks_8.30.1_windows_x64.zip", "d29144deff3a68aa93ced33dddf84b7fdc26070add4aa0f4513094c8332afc4e"},
	{"windows-arm64", "gitleaks_8.30.1_windows_arm64.zip", "b95f5e4f5c425cedca7ee203d9afd29597e692c4924a12ed42f970537c72cc0f"},
}, nil}

// secretsScanCommand is what the secrets task runs: gitleaks over every commit, with each
// finding redacted and named by its rule. Tasks run in mise's environment, which has the
// pinned gitleaks on the PATH.
const secretsScanCommand = "gitleaks git --redact --verbose --no-banner --no-color" //nolint:gosec // G101: a gitleaks command line, not a credential

// secretsHookCommand scans the staged changes before a commit is made, redacted like the
// task. A hook runs outside mise's environment, so mise puts the pinned gitleaks on the PATH.
const secretsHookCommand = "mise exec -- gitleaks git --staged --redact --verbose --no-banner --no-color" //nolint:gosec // G101: a gitleaks command line, not a credential

// secretsTask is the one-line mise task that scans every commit with the pinned gitleaks.
// It redacts what it finds and names the rule, so a leak is reported without being
// printed again. gitleaks reads a .gitleaks.toml in the project's root, so a configuration
// the project already has applies and init writes none.
func secretsTask() string {
	return "\n[tasks.secrets]\n" +
		"description = \"Scan the commits for credentials with gitleaks\"\n" +
		"run = \"" + secretsScanCommand + "\"\n"
}

// The scan is an inspection, so it runs after every command that rewrites the staged files
// and reads what the commit will hold.
func init() {
	register(check{name: "secret-scanning", doc: "secret-scanning.md", plan: func(port.Stacks) *contribution {
		return &contribution{
			tools:     []tool{gitleaks},
			tasks:     secretsTask(),
			preCommit: []hookCommand{{hookInspect, secretsHookCommand}},
		}
	}})
}
