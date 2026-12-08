package project

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// golangciMerge merges init's golangci-lint configuration into the project's. The
// project's linters, settings, exclusions and comments stay; init adds its custom
// linter, the linters it enables and its own patterns and exclusions. It never sets
// linters.default, which is the project's choice.
func golangciMerge() *yamlMerge {
	return &yamlMerge{
		name:  ".golangci.yml",
		check: golangciVersion,
		kept:  map[string]bool{"linters.default": true},
		closed: map[string]bool{
			"linters.settings.funlen": true, "linters.settings.nolintlint": true, "linters.settings.usetesting": true,
		},
		lists: map[string]func(*yaml.Node) string{
			"linters.enable":                    scalarIdentity,
			"linters.settings.forbidigo.forbid": fieldIdentity("pattern"),
			"linters.exclusions.rules":          contentIdentity,
		},
	}
}

// customGCLMerge merges init's custom-gcl configuration into the project's.
func customGCLMerge() *yamlMerge {
	return &yamlMerge{
		name:  ".custom-gcl.yml",
		lists: map[string]func(*yaml.Node) string{"plugins": fieldIdentity("module")},
	}
}

func golangciVersion(root *yaml.Node) error {
	at := lookup(root, "version")
	if at >= 0 && root.Content[at+1].Value == "2" {
		return nil
	}
	return errors.New(".golangci.yml is not a golangci-lint v2 configuration: it has no version: \"2\". " +
		"Migrate it with golangci-lint migrate, or move it aside, then run init again")
}

// planYAML merges the generated file called name into the one the project has,
// taking the generated one out of generated. It writes nothing. A file generated
// for a stack the project does not have is not in generated and is left alone.
func planYAML(root configurationRoot, generated files, name string, merge *yamlMerge) (fileMerge, error) {
	data := take(generated, name)
	if data == nil {
		return fileMerge{action: keep}, nil
	}
	if err := checkParents(root, name); err != nil {
		return fileMerge{}, err
	}
	info, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fileMerge{name: name, action: create, data: data}, nil
	case err != nil:
		return fileMerge{}, err
	case !info.Mode().IsRegular():
		return fileMerge{}, errors.New(name + " must be a regular file")
	}
	existing, err := root.ReadFile(name)
	if err != nil {
		return fileMerge{}, err
	}
	merged, changed, err := merge.merge(existing, data)
	switch {
	case err != nil:
		return fileMerge{}, err
	case !changed:
		return fileMerge{action: keep, data: merged, notes: merge.notes}, nil
	}
	return fileMerge{name: name, action: replace, data: merged, notes: merge.notes}, nil
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9._/+=:@%-]+$`)

// customBinary is the command path of the binary golangci-lint custom builds from
// the .custom-gcl.yml in data: its destination joined with its name.
func customBinary(data []byte) (string, error) {
	build := struct {
		Name        string `yaml:"name"`
		Destination string `yaml:"destination"`
	}{Name: "custom-gcl", Destination: "."}
	if err := yaml.Unmarshal(data, &build); err != nil {
		return "", err
	}
	binary := path.Join(build.Destination, build.Name)
	if !path.IsAbs(binary) {
		binary = "./" + binary
	}
	if !plainPath.MatchString(binary) {
		binary = "'" + strings.ReplaceAll(binary, "'", `'\''`) + "'"
	}
	return binary, nil
}
