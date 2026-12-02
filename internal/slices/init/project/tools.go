package project

import (
	"fmt"
	"strings"

	"github.com/donvargaxdev/anti-slop/internal/slices/init/port"
)

const minimumMise = "2026.10.22"

type release struct {
	platform string
	asset    string
	checksum string
}

type tool struct {
	key, version, repository string
	releases                 []release
}

const stylesURL = "https://github.com/tbhb/vale-ai-tells/releases/download/v1.37.0/ai-tells.zip"
const stylesSHA = "f8d1e981abbfbac1aa092d1623a1ac9bc935f0b15e8071e7a072915abddf0570"
const stylesKey = "http:ai-tells"

var reviewdog = tool{"github:reviewdog/reviewdog", "0.21.0", "reviewdog/reviewdog", []release{
	{"linux-x64", "reviewdog_0.21.0_Linux_x86_64.tar.gz", "ad5ce7d5ffa52aaa7ec8710a8fa764181b6cecaab843cc791e1cce1680381569"},
	{"linux-arm64", "reviewdog_0.21.0_Linux_arm64.tar.gz", "b6aff657b39e9267a258e8fa66d616f7221aec5975d0251dac76043bad0fa177"},
	{"macos-x64", "reviewdog_0.21.0_Darwin_x86_64.tar.gz", "9baadb110c87f22c55688cf4a966acce3006c7a4a962732d6c8b45234c454c6e"},
	{"macos-arm64", "reviewdog_0.21.0_Darwin_arm64.tar.gz", "c28def83af6c5aa8728d6d18160546afd3e5a219117715a2c6c023bd16f14d10"},
	{"windows-x64", "reviewdog_0.21.0_Windows_x86_64.tar.gz", "97c733e492dec1fd83b9342c25a384d5ab6ebfa72b6978346e9a436cad1853f6"},
	{"windows-arm64", "reviewdog_0.21.0_Windows_arm64.tar.gz", "72abe9907454c5697777cfff1d0d03db8f5a9fd6950c609ca397a90d41ab65d7"},
}}

var golangci = tool{"github:golangci/golangci-lint", "2.14.0", "golangci/golangci-lint", []release{
	{"linux-x64", "golangci-lint-2.14.0-linux-amd64.tar.gz", "ab90aeb7b066f92a33415b638a50fe5344bbb75a0d32ad30cc248d88f81032ab"},
	{"linux-arm64", "golangci-lint-2.14.0-linux-arm64.tar.gz", "ee7ec5f3453d15ddf106fae5a4d6c71737712348a979d1fe9cd52ec7ea299bae"},
	{"macos-x64", "golangci-lint-2.14.0-darwin-amd64.tar.gz", "a5667c1c3536be1740133213e1e822bfb8f0d98ea12903174d6d5f635e4ed68d"},
	{"macos-arm64", "golangci-lint-2.14.0-darwin-arm64.tar.gz", "5ef5f36a7147e91dc58ef9ef4d11bb7bad5ead0c76eb6c01327a73c641d1dcc3"},
	{"windows-x64", "golangci-lint-2.14.0-windows-amd64.zip", "b15f903d1649283a2ab6e8d2f0c317eaf1f9f6b3763950e7e8b7e72a43dd724f"},
	{"windows-arm64", "golangci-lint-2.14.0-windows-arm64.zip", "6399496aef883e5d2f77ea93e6e54fdd05bc2695f64071d8de0b0579cad92274"},
}}

var vale = tool{"github:vale-cli/vale", "3.15.2", "vale-cli/vale", []release{
	{"linux-x64", "vale_3.15.2_Linux_64-bit.tar.gz", "fc72e64454d6bd7af91905d4faebbf411bae3eec17bb572f4101311212bc0d9e"},
	{"linux-arm64", "vale_3.15.2_Linux_arm64.tar.gz", "e8240a3304e2c07b0476d30423f241a80296865cf6d2b78b128fb7e4e14cbb69"},
	{"macos-x64", "vale_3.15.2_macOS_64-bit.tar.gz", "5d56b292f1612758f6d9e8d735dd739aec4e475830d0ba8c1e0ef7d8f08fa198"},
	{"macos-arm64", "vale_3.15.2_macOS_arm64.tar.gz", "d3f613ff9226935ace08895fc8557206f309cdbd3a81881d86b6ab5b8b408757"},
	{"windows-x64", "vale_3.15.2_Windows_64-bit.zip", "062834458ab700ffb3a9fbb02099762efc9f48a62e1a88b835674d729af03ddc"},
}}

var goArchLint = tool{"github:fe3dback/go-arch-lint", "1.19.2", "fe3dback/go-arch-lint", []release{
	{"linux-x64", "go-arch-lint_1.19.2_linux_amd64.tar.gz", "09bbdb8f2e8a578806e20e1dd28dba04b47026e21ae520cdb3157f95d9b2e23b"},
	{"linux-arm64", "go-arch-lint_1.19.2_linux_arm64.tar.gz", "41f6dea32cfe0cc03ffe5fd1cf7cfb4137f1fe8f183ae0a9139bf96d1bd1a6bf"},
	{"macos-x64", "go-arch-lint_1.19.2_darwin_amd64.tar.gz", "e2d8e398b41d2b4232bb58cf7d15379438b74a011e0fc51f7931aea2f9beb633"},
	{"macos-arm64", "go-arch-lint_1.19.2_darwin_arm64.tar.gz", "b5a63ead2d0b04b2e70ea4ac51d4bdab65c47d1d7c0907009ff3741c590a4251"},
	{"windows-x64", "go-arch-lint_1.19.2_windows_amd64.zip", "2e074e849b847c6700aff4d8f38a288d4cfa4809f36c50ccf6128691e21a819e"},
	{"windows-arm64", "go-arch-lint_1.19.2_windows_arm64.zip", "3f2d7314eb7a4955a9c9978ee32a1875e032047f5d530e52f18ee0d6222aefd8"},
}}

var goTestCoverage = tool{"github:vladopajic/go-test-coverage", "2.23.0", "vladopajic/go-test-coverage", []release{
	{"linux-x64", "go-test-coverage_v2.23.0_linux_amd64.tar.gz", "5a19fb5858e73888e287bf09930b72f91c44f846826665fc06f17a6bd7cac948"},
	{"linux-arm64", "go-test-coverage_v2.23.0_linux_arm64.tar.gz", "db5f159b42397b903206860e252bdca928aff4471684277b1384e23156bc2072"},
	{"macos-x64", "go-test-coverage_v2.23.0_darwin_amd64.tar.gz", "31dfc79e4e27b32cd2dc3b92ced88e2afec101d5bfedba6d5bbc675f0cdc383e"},
	{"macos-arm64", "go-test-coverage_v2.23.0_darwin_arm64.tar.gz", "0918a0eb6f044f9da1b47720415046861ae5b3917c9d7e826cf9e635ebfc4e54"},
	{"windows-x64", "go-test-coverage_v2.23.0_windows_amd64.zip", "2c1942048eba9da3a0c235565e547fc58d0bbf9d2f518072afa895fa5ed97c4f"},
	{"windows-arm64", "go-test-coverage_v2.23.0_windows_arm64.zip", "579d7caf79c91e226e2cd5883e2e05c221773b22461d960cb8be7afd0c4a13b8"},
}}

// builtFromModule are the tools mise builds from their module with the go backend, with
// the module and the checksum go.sum holds for the pinned version.
var builtFromModule = map[string]struct{ module, sum string }{
	govulncheckKey: {"golang.org/x/vuln", govulncheckSum},
	goLicensesKey:  {"github.com/google/go-licenses/v2", goLicensesSum},
}

const oxlintVersion = "1.92.0"
const landminesVersion = "0.3.2"

const typeScriptTools = `node = "26.12.1"
"npm:oxlint" = { version = "` + oxlintVersion + `", minimum_release_age = "7d", allow_builds = false }
"npm:@interfere/landmines" = { version = "` + landminesVersion + `", minimum_release_age = "7d", allow_builds = false }
`

const npmSettings = `
[settings.npm]
package_manager = "aube"
`

func nativeTools(stacks port.Stacks) []tool {
	tools := []tool{reviewdog}
	if stacks.Go {
		tools = append(tools, golangci)
	}
	if stacks.Layers != nil {
		tools = append(tools, goArchLint)
	}
	if stacks.Floors != nil {
		tools = append(tools, goTestCoverage)
	}
	if stacks.Vulncheck {
		tools = append(tools, tool{key: govulncheckKey, version: govulncheckVersion})
	}
	if stacks.Notices != "" {
		tools = append(tools, tool{key: goLicensesKey, version: goLicensesVersion})
	}
	if stacks.Prose {
		styles := tool{key: stylesKey, version: "1.37.0"}
		for _, platform := range []string{"linux-x64", "linux-arm64", "macos-x64", "macos-arm64", "windows-x64"} {
			styles.releases = append(styles.releases, release{platform, stylesURL, stylesSHA})
		}
		tools = append(tools, vale, styles)
	}
	return tools
}

func nativePins(tools []tool) (string, string) {
	var config, lock strings.Builder
	for _, tool := range tools {
		if built, ok := builtFromModule[tool.key]; ok {
			fmt.Fprintf(&config, "# %s is built from %s, whose go.sum checksum is %s\n", tool.key, built.module, built.sum)
		}
		if tool.key == stylesKey {
			fmt.Fprintf(&config, "%q = { version = %q, url = %q, strip_components = 0 }\n", tool.key, tool.version, stylesURL)
		} else {
			fmt.Fprintf(&config, "%q = %q\n", tool.key, tool.version)
		}
		fmt.Fprintf(&lock, "\n[[tools.%q]]\nversion = %q\nbackend = %q\nspecifiers = [%q]\n",
			tool.key, tool.version, tool.key, tool.version)
		if tool.key == stylesKey {
			fmt.Fprint(&lock, "options = { strip_components = \"0\" }\n")
		}
		for _, release := range tool.releases {
			url := release.asset
			if tool.repository != "" {
				url = fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", tool.repository, tool.version, url)
			}
			fmt.Fprintf(&lock, "\n[tools.%q.%q]\nchecksum = %q\nurl = %q\n",
				tool.key, "platforms."+release.platform, "sha256:"+release.checksum, url)
		}
	}
	return config.String(), lock.String()
}
