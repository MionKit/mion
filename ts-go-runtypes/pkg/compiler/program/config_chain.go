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

// configFile is one tsconfig in an `extends` chain; path is the key tsgo tracks it by.
type configFile struct {
	name string
	path tspath.Path
}

// extendsRecorder caches nothing, only records each config's resolved bases in order.
// tsgo bypasses it on a cycle and never calls it for a base it cannot find.
type extendsRecorder struct {
	bases map[tspath.Path][]configFile
}

func (recorder *extendsRecorder) GetExtendedConfig(fileName string, path tspath.Path, resolutionStack []tspath.Path, host tsoptions.ParseConfigHost) *tsoptions.ExtendedConfigCacheEntry {
	parent := resolutionStack[len(resolutionStack)-1]
	recorder.bases[parent] = append(recorder.bases[parent], configFile{name: fileName, path: path})
	return tsoptions.ParseExtendedConfig(fileName, path, resolutionStack, host, recorder)
}

// ConfigChain lists configPath and every config it extends, highest precedence first, as tsc merges them.
// tsgo resolves each `extends` (relative path or package specifier); a missing base or a cycle adds nothing.
func ConfigChain(configPath string) []string {
	if absolute, err := filepath.Abs(configPath); err == nil {
		configPath = absolute
	}
	// tsgo panics on a Windows path's backslashes.
	configPath = tspath.NormalizePath(configPath)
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
