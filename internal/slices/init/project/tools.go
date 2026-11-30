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
