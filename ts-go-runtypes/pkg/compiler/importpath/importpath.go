// Package importpath keeps the target of an import mion writes as data and spells it once, for the file it goes
// into: virtual (`rtmod:/…`) for a host serving modules by id, a relative path for a file written to disk.
package importpath

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// Root is what a Target's Path is below; for Types, Rpc and Api its name is the directory under the gen dir.
type Root string

const (
	// Types is a generated module: under <genDir>/types from a developer's file, a sibling from another module.
	Types Root = "types"
	// Rpc is a file under <genDir>/rpc, its Path carrying the extension.
	Rpc Root = constants.RpcModuleDir
	// Api is a module under <genDir>/api, always `.js`.
	Api Root = constants.ApiModuleDir
	// Source is a project file by absolute path.
	Source Root = "source"
	// Package is a package specifier, spelled as is.
	Package Root = "package"
)

// Target is one import's target; Path is a module basename for Types and Api.
type Target struct {
	Root Root   `json:"root"`
	Path string `json:"path"`
}

func Module(basename string) Target    { return Target{Root: Types, Path: basename} }
func RpcFile(file string) Target       { return Target{Root: Rpc, Path: file} }
func ApiModule(basename string) Target { return Target{Root: Api, Path: basename} }
func SourceFile(abs string) Target     { return Target{Root: Source, Path: abs} }
func PackageSpec(spec string) Target   { return Target{Root: Package, Path: spec} }

func (target Target) IsZero() bool { return target == Target{} }

// Virtual is the spelling a host serving modules by id reads, and the key imports sort and hash on.
func (target Target) Virtual() string {
	switch target.Root {
	case Types:
		return constants.EntryModulePrefix + target.Path + constants.EntryModuleSuffix
	case Rpc:
		return constants.RpcModulePrefix + target.Path
	case Api:
		return constants.ApiModulePrefix + target.Path + constants.EntryModuleSuffix
	case Source:
		return constants.TypeSourcePrefix + target.Path
	case Package:
		return target.Path
	}
	panic("importpath: unknown root " + string(target.Root))
}

// Speller spells a target for one file.
type Speller func(Target) string

// Virtual spells every target virtually.
func Virtual(target Target) string { return target.Virtual() }

// ModuleSpeller is the Speller for each module a render writes, by module basename.
type ModuleSpeller func(moduleBasename string) Speller

// VirtualModules spells every module's imports virtually: the wire.
func VirtualModules(string) Speller { return Virtual }

// OnDisk spells for modules written at <rootDir>/<basename><ext>, their Types deps siblings under rootDir. A
// source that cannot be related stays absolute; Rpc and Api, which no module imports, stay virtual.
func OnDisk(rootDir, ext string) ModuleSpeller {
	return func(moduleBasename string) Speller {
		return func(target Target) string {
			switch target.Root {
			case Types:
				return EnsureDotPrefix(RelPosix(path.Dir(moduleBasename), target.Path)) + ext
			case Source:
				modulePath := filepath.Join(rootDir, filepath.FromSlash(moduleBasename))
				if rel, ok := relFromDir(filepath.Dir(modulePath), target.Path); ok {
					return rel
				}
				return target.Path
			case Rpc, Api, Package:
				return target.Virtual()
			}
			panic("importpath: unknown root " + string(target.Root))
		}
	}
}

// AtFile spells for a developer's file written at filePath, the gen dir at genDir, Types modules ending in ext.
// A target filepath.Rel cannot relate (mismatched absolute and relative bases) keeps its virtual spelling.
func AtFile(filePath, genDir, ext string) Speller {
	fileDir := filepath.Dir(filePath)
	return func(target Target) string {
		rel, ok := "", false
		switch target.Root {
		case Types:
			rel, ok = relFromDir(fileDir, inGenDir(genDir, target))
			rel += ext
		case Rpc:
			rel, ok = relFromDir(fileDir, inGenDir(genDir, target))
		case Api:
			rel, ok = relFromDir(fileDir, inGenDir(genDir, target))
			rel += constants.EntryModuleSuffix
		case Source:
			rel, ok = relFromDir(fileDir, target.Path)
		case Package:
			rel, ok = target.Path, true
		}
		if !ok {
			return target.Virtual()
		}
		return rel
	}
}

// inGenDir is a Types, Rpc or Api target's path under the gen dir, without the module extension.
func inGenDir(genDir string, target Target) string {
	return filepath.Join(genDir, string(target.Root), filepath.FromSlash(target.Path))
}

// relFromDir is target relative to dir as an import specifier, false when filepath.Rel cannot relate them.
func relFromDir(dir, target string) (string, bool) {
	rel, err := filepath.Rel(dir, filepath.FromSlash(target))
	if err != nil {
		return "", false
	}
	return EnsureDotPrefix(filepath.ToSlash(rel)), true
}

// RelPosix returns target relative to baseDir, both slash-separated POSIX paths.
func RelPosix(baseDir, target string) string {
	if baseDir == "." || baseDir == "" {
		return target
	}
	baseParts := strings.Split(baseDir, "/")
	targetParts := strings.Split(target, "/")
	common := 0
	for common < len(baseParts) && common < len(targetParts) && baseParts[common] == targetParts[common] {
		common++
	}
	segments := make([]string, 0, len(baseParts)-common+len(targetParts)-common)
	for i := common; i < len(baseParts); i++ {
		segments = append(segments, "..")
	}
	segments = append(segments, targetParts[common:]...)
	if len(segments) == 0 {
		return "."
	}
	return strings.Join(segments, "/")
}

// EnsureDotPrefix makes a relative specifier import-resolvable. The check is on the `./` / `../` segment, not
// the first byte: a dot-folder target like `.mion/types/x.js` starts with a dot yet is BARE until prefixed.
func EnsureDotPrefix(rel string) string {
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "./") || strings.HasPrefix(rel, "../") {
		return rel
	}
	return "./" + rel
}
