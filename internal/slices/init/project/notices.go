package project

import (
	_ "embed"
	"strings"
)

//go:embed templates/notices.sh
var noticesScriptTemplate string

//go:embed templates/notices.toml
var noticesTask string

// noticesScriptFile is the script that writes the notices, the same for every project.
const noticesScriptFile = ".anti-slop/notices.sh"

// goLicensesKey is the mise backend that builds go-licenses from its module. The
// project's own Go builds it, so the pin is the module's version and the h1 checksum
// go.sum holds for it, which the script compares with the one the binary was built from.
const goLicensesKey = "go:github.com/google/go-licenses/v2"

const (
	goLicensesVersion = "2.0.1"
	goLicensesSum     = "h1:ti+9bi5o7DKbeeg5eBb/uZTgsaPNoJaLCh93cRcXsW8="
)

func noticesScript() []byte {
	return []byte(strings.NewReplacer("@VERSION@", "v"+goLicensesVersion, "@SUM@", goLicensesSum).
		Replace(noticesScriptTemplate))
}
