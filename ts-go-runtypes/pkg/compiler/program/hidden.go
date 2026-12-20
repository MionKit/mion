package program

import (
	"time"

	"github.com/microsoft/typescript-go/shim/tspath"
	vfspkg "github.com/microsoft/typescript-go/shim/vfs"
)

// Hidden makes the code files under Dir absent from a program, except the Visible ones and the config's own root files.
type Hidden struct {
	Dir     string
	Visible []string
}

// hiddenFS answers as if a hidden file, and a directory holding no visible file, did not exist. Writes pass through.
type hiddenFS struct {
	base          vfspkg.FS
	dir           string
	visible       map[string]bool
	visibleDirs   map[string]bool
	compareOpts   tspath.ComparePathsOptions
	caseSensitive bool
}

func newHiddenFS(base vfspkg.FS, dir string, visible []string) *hiddenFS {
	caseSensitive := base.UseCaseSensitiveFileNames()
	hidden := &hiddenFS{
		base: base, dir: tspath.NormalizePath(dir), visible: map[string]bool{}, visibleDirs: map[string]bool{},
		compareOpts: tspath.ComparePathsOptions{UseCaseSensitiveFileNames: caseSensitive}, caseSensitive: caseSensitive,
	}
	for _, file := range visible {
		file = tspath.NormalizePath(file)
		if !hidden.under(file) {
			continue
		}
		hidden.visible[hidden.key(file)] = true
		for dir := tspath.GetDirectoryPath(file); hidden.under(dir); dir = tspath.GetDirectoryPath(dir) {
			hidden.visibleDirs[hidden.key(dir)] = true
			if dir == hidden.dir {
				break
			}
		}
	}
	return hidden
}

func (hidden *hiddenFS) key(path string) string {
	return tspath.GetCanonicalFileName(tspath.NormalizePath(path), hidden.caseSensitive)
}

func (hidden *hiddenFS) under(path string) bool {
	return tspath.ContainsPath(hidden.dir, tspath.NormalizePath(path), hidden.compareOpts)
}

// hidesFile hides only code a program could load: a `package.json` or other config stays readable, even with the
// whole project under the hidden dir.
func (hidden *hiddenFS) hidesFile(path string) bool {
	return hidden.under(path) && !hidden.visible[hidden.key(path)] &&
		(tspath.HasTSFileExtension(path) || tspath.HasJSFileExtension(path))
}

func (hidden *hiddenFS) hidesDir(path string) bool {
	return hidden.under(path) && !hidden.visibleDirs[hidden.key(path)]
}

func (hidden *hiddenFS) UseCaseSensitiveFileNames() bool { return hidden.caseSensitive }

func (hidden *hiddenFS) FileExists(path string) bool {
	return !hidden.hidesFile(path) && hidden.base.FileExists(path)
}

func (hidden *hiddenFS) ReadFile(path string) (string, bool) {
	if hidden.hidesFile(path) {
		return "", false
	}
	return hidden.base.ReadFile(path)
}

func (hidden *hiddenFS) WriteFile(path string, data string) error {
	return hidden.base.WriteFile(path, data)
}

func (hidden *hiddenFS) AppendFile(path string, data string) error {
	return hidden.base.AppendFile(path, data)
}

func (hidden *hiddenFS) Remove(path string) error { return hidden.base.Remove(path) }

func (hidden *hiddenFS) Chtimes(path string, accessTime time.Time, modTime time.Time) error {
	return hidden.base.Chtimes(path, accessTime, modTime)
}

func (hidden *hiddenFS) DirectoryExists(path string) bool {
	return !hidden.hidesDir(path) && hidden.base.DirectoryExists(path)
}

func (hidden *hiddenFS) GetAccessibleEntries(path string) vfspkg.Entries {
	if hidden.hidesDir(path) {
		return vfspkg.Entries{}
	}
	entries := hidden.base.GetAccessibleEntries(path)
	files := make([]string, 0, len(entries.Files))
	for _, name := range entries.Files {
		if !hidden.hidesFile(tspath.CombinePaths(path, name)) {
			files = append(files, name)
		}
	}
	directories := make([]string, 0, len(entries.Directories))
	for _, name := range entries.Directories {
		if !hidden.hidesDir(tspath.CombinePaths(path, name)) {
			directories = append(directories, name)
		}
	}
	return vfspkg.Entries{Files: files, Directories: directories}
}

func (hidden *hiddenFS) Stat(path string) vfspkg.FileInfo {
	info := hidden.base.Stat(path)
	if info == nil || (info.IsDir() && hidden.hidesDir(path)) || (!info.IsDir() && hidden.hidesFile(path)) {
		return nil
	}
	return info
}

func (hidden *hiddenFS) WalkDir(root string, walkFn vfspkg.WalkDirFunc) error {
	return hidden.base.WalkDir(root, func(path string, entry vfspkg.DirEntry, err error) error {
		if entry != nil && entry.IsDir() && hidden.hidesDir(path) {
			return vfspkg.SkipDir
		}
		if entry != nil && !entry.IsDir() && hidden.hidesFile(path) {
			return nil
		}
		return walkFn(path, entry, err)
	})
}

func (hidden *hiddenFS) Realpath(path string) string { return hidden.base.Realpath(path) }
