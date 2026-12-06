package project

import (
	"errors"
	"io/fs"
	"strings"
)

// pinsNode is whether the project pins its own Node version in .node-version.
func pinsNode(root configurationRoot) (bool, error) {
	info, err := root.Lstat(".node-version")
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && info.Mode().IsRegular(), err
}

// readExisting is the contents of the file called name, and whether the project has it.
func readExisting(root configurationRoot, name string) ([]byte, bool, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New(name + " already exists and is not a regular file")
	}
	data, err := root.ReadFile(name)
	return data, err == nil, err
}

// planMise merges the generated mise.toml and mise.lock into the project's, taking both out
// of generated. It writes nothing.
func planMise(root configurationRoot, generated files) (mise, lock fileMerge, err error) {
	wantMise, wantLock := take(generated, miseFile), take(generated, lockFile)
	haveMise, hasMise, err := readExisting(root, miseFile)
	if err != nil {
		return fileMerge{}, fileMerge{}, err
	}
	haveLock, hasLock, err := readExisting(root, lockFile)
	if err != nil {
		return fileMerge{}, fileMerge{}, err
	}
	merged, err := MergeMise(haveMise, haveLock, wantMise, wantLock)
	if err != nil {
		return fileMerge{}, fileMerge{}, err
	}
	for name := range generated {
		for _, folder := range merged.Unlocked {
			if strings.HasPrefix(name, folder+"/") {
				delete(generated, name)
			}
		}
	}
	mise = fileMerge{name: miseFile, action: changeOf(hasMise, merged.MiseChanged), data: merged.Mise, notes: merged.Notes}
	lock = fileMerge{name: lockFile, action: changeOf(hasLock, merged.LockChanged), data: merged.Lock}
	return mise, lock, nil
}

func changeOf(exists, changed bool) change {
	switch {
	case !exists:
		return create
	case changed:
		return replace
	}
	return keep
}
