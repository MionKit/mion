package program

import (
	"path/filepath"
	"slices"

	"github.com/microsoft/typescript-go/shim/bundled"
	"github.com/microsoft/typescript-go/shim/compiler"
	"github.com/microsoft/typescript-go/shim/tsoptions"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs/cachedvfs"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"
)

// configFile is one tsconfig in an `extends` chain: its file name and the path tsgo keys it by.
type configFile struct {
	name string
	path tspath.Path
}

// extendsRecorder is an ExtendedConfigCache that caches nothing: it notes, per config, the bases tsgo resolved for
// its `extends`, in order. tsgo bypasses it on a cycle and never calls it for a base it cannot find.
type extendsRecorder struct {
	bases map[tspath.Path][]configFile
}

func (recorder *extendsRecorder) GetExtendedConfig(fileName string, path tspath.Path, resolutionStack []tspath.Path, host tsoptions.ParseConfigHost) *tsoptions.ExtendedConfigCacheEntry {
	parent := resolutionStack[len(resolutionStack)-1]
	recorder.bases[parent] = append(recorder.bases[parent], configFile{name: fileName, path: path})
	return tsoptions.ParseExtendedConfig(fileName, path, resolutionStack, host, recorder)
}

// ConfigChain lists configPath and every config it extends, highest precedence first, as tsc merges them: the
// file itself, then its last `extends` entry's chain, then the one before. tsgo resolves each `extends` itself
// (relative to the declaring file, or a package specifier); a missing base or a cycle adds nothing.
func ConfigChain(configPath string) []string {
	if absolute, err := filepath.Abs(configPath); err == nil {
		configPath = absolute
	}
	fileSystem := bundled.WrapFS(cachedvfs.From(osvfs.FS()))
	directory := tspath.GetDirectoryPath(configPath)
	host := compiler.NewCompilerHost(directory, fileSystem, bundled.LibPath(), nil, nil)
	root := configFile{name: configPath, path: tspath.ToPath(configPath, directory, fileSystem.UseCaseSensitiveFileNames())}
	recorder := &extendsRecorder{bases: map[tspath.Path][]configFile{}}
	tsoptions.ParseExtendedConfig(root.name, root.path, nil, host, recorder)

	var chain []string
	var visit func(file configFile, visiting []tspath.Path)
	visit = func(file configFile, visiting []tspath.Path) {
		if slices.Contains(visiting, file.path) {
			return
		}
		chain = append(chain, file.name)
		visiting = append(visiting, file.path)
		bases := recorder.bases[file.path]
		for i := len(bases) - 1; i >= 0; i-- {
			visit(bases[i], visiting)
		}
	}
	visit(root, nil)
	return chain
}
