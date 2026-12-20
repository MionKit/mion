package apitypes

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnindex"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/apitypes/apitypesmeta"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// mionPeers are the packages every client of a mion API builds against.
var mionPeers = []string{"@mionjs/core", "@mionjs/router", "@mionjs/run-types"}

// PackageInput is everything a types-only package is made of.
type PackageInput struct {
	ServerRoot string // the directory of the server's package.json
	Name       string // "" for `<server name>-types`
	Version    string // "" for the server's version
	Trimmed    *Output
	// PureFnArtifact is the server's `mion-pure-fns/` content, path inside the directory to text.
	PureFnArtifact map[string]string
	Manifest       string
	Compiler       string
	// FixedTuples is the tuple wire the server was built with, which a client must share.
	FixedTuples bool
}

type serverPackage struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	License              string            `json:"license,omitempty"`
	Author               json.RawMessage   `json:"author,omitempty"`
	Repository           json.RawMessage   `json:"repository,omitempty"`
	Homepage             string            `json:"homepage,omitempty"`
	Dependencies         map[string]string `json:"dependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

// typesPackage is the package.json written, fields in the order a reader expects them.
type typesPackage struct {
	Name             string            `json:"name"`
	Version          string            `json:"version"`
	Description      string            `json:"description"`
	License          string            `json:"license,omitempty"`
	Author           json.RawMessage   `json:"author,omitempty"`
	Repository       json.RawMessage   `json:"repository,omitempty"`
	Homepage         string            `json:"homepage,omitempty"`
	Types            string            `json:"types"`
	Exports          map[string]any    `json:"exports"`
	Files            []string          `json:"files"`
	Mion             map[string]string `json:"mion"`
	PeerDependencies map[string]string `json:"peerDependencies"`
}

// BuildPackage returns files by root-relative slash path, and a warning per package whose pure fns could not be copied.
func BuildPackage(input PackageInput) (map[string]string, []string, error) {
	content, err := os.ReadFile(filepath.Join(input.ServerRoot, "package.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("api types: read the server package.json: %w", err)
	}
	var server serverPackage
	if err := json.Unmarshal(content, &server); err != nil {
		return nil, nil, fmt.Errorf("api types: parse the server package.json: %w", err)
	}
	if server.Name == "" {
		return nil, nil, fmt.Errorf("api types: the server package.json has no name: its pure fn ids and the marker need one")
	}
	files := map[string]string{}
	for rel, text := range input.Trimmed.Files {
		files[rel] = text
	}
	artifact, foreignIDs, err := reachedArtifact(input.PureFnArtifact, input.Trimmed.Files)
	if err != nil {
		return nil, nil, err
	}
	for rel, text := range artifact {
		files[path.Join(constants.PureFnArtifactDir, filepath.ToSlash(rel))] = text
	}
	vendor := vendorPureFns(input.ServerRoot, foreignIDs)
	maps.Copy(files, vendor.files)
	files[path.Join(constants.ApiTypesManifestDir, constants.ApiModuleDir, constants.ApiManifestFile)] = input.Manifest
	marker := apitypesmeta.Marker{
		Format: apitypesmeta.MarkerFormatPlain, Package: server.Name, Compiler: input.Compiler, BuildVersion: input.Trimmed.BuildVersion,
		FixedTuples: input.FixedTuples,
	}
	if len(vendor.dirs) > 0 {
		marker.Format, marker.Vendored = apitypesmeta.MarkerFormatVendored, vendor.dirs
	}
	files[constants.ApiTypesMarkerFile] = marker.Render()
	artifactPeers := vendor.peers

	peers := map[string]string{}
	for _, name := range append(append(append([]string(nil), mionPeers...), input.Trimmed.Externals...), artifactPeers...) {
		if name != server.Name {
			peers[name] = rangeOf(input.ServerRoot, name, server)
		}
	}
	topLevel := map[string]bool{}
	for rel := range files {
		topLevel[strings.SplitN(rel, "/", 2)[0]] = true
	}
	published := make([]string, 0, len(topLevel))
	for entry := range topLevel {
		published = append(published, entry)
	}
	sort.Strings(published)
	entry := "./" + input.Trimmed.Entry
	pkg := typesPackage{
		Name: input.Name, Version: input.Version,
		Description: "Types-only client package for " + server.Name + ", built by `mion api-types`.",
		License:     server.License, Author: server.Author, Repository: server.Repository, Homepage: server.Homepage,
		Types: entry,
		// "./*" lets a client that writes its own .d.ts name a type from any kept file (TS2883 otherwise).
		Exports:          map[string]any{".": map[string]string{"types": entry}, "./*": map[string]string{"types": "./*.d.ts"}},
		Files:            published,
		Mion:             map[string]string{"apiTypes": "./" + constants.ApiTypesMarkerFile},
		PeerDependencies: peers,
	}
	if pkg.Name == "" {
		pkg.Name = server.Name + "-types"
	}
	if pkg.Version == "" {
		pkg.Version = server.Version
	}
	if pkg.Version == "" {
		pkg.Version = "0.0.0"
	}
	encoded, _ := json.MarshalIndent(pkg, "", "  ")
	files["package.json"] = string(encoded) + "\n"
	return files, vendor.warnings, nil
}

// reachedArtifact keeps the ids the declarations name and every override (it moves its type's id anywhere), with deps.
// It returns the ids other packages own.
func reachedArtifact(artifact, declarations map[string]string) (map[string]string, []string, error) {
	indexText, ok := artifact[constants.PureFnArtifactIndexFile]
	if !ok {
		return nil, nil, nil
	}
	index, err := purefnindex.ParseArtifactIndex([]byte(indexText))
	if err != nil {
		return nil, nil, fmt.Errorf("api types: the server's %s/%s: %w", constants.PureFnArtifactDir, constants.PureFnArtifactIndexFile, err)
	}
	listed := map[string]bool{}
	literals := stringLiterals(declarations)
	var pending []string
	for _, row := range index.PureFns {
		listed[row.ID] = true
		if literals[row.ID] {
			pending = append(pending, row.ID)
		}
	}
	for _, override := range index.Overrides {
		pending = append(pending, override.ID)
	}
	reached := map[string]bool{}
	foreign := map[string]bool{}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		if reached[id] || !listed[id] {
			continue
		}
		reached[id] = true
		entry, err := purefnindex.ReadModule(id, artifact[purefnindex.ModulePath(id)])
		if err != nil {
			return nil, nil, fmt.Errorf("api types: the server's pure fn %s: %w", id, err)
		}
		for _, dependency := range entry.PureFnDependencies {
			pending = append(pending, dependency)
			if owner := purefnindex.PackageOfID(dependency); owner != "" && owner != index.Package {
				foreign[dependency] = true
			}
		}
	}
	if len(reached) == 0 {
		return nil, nil, nil
	}
	kept := map[string]string{}
	rows := index.PureFns[:0:0]
	for _, row := range index.PureFns {
		if reached[row.ID] {
			rows = append(rows, row)
			kept[purefnindex.ModulePath(row.ID)] = artifact[purefnindex.ModulePath(row.ID)]
		}
	}
	index.PureFns = rows
	kept[constants.PureFnArtifactIndexFile] = string(index.Render())
	return kept, slices.Sorted(maps.Keys(foreign)), nil
}

// stringLiterals are the declarations' string literal texts, where a pure fn id is written (`PureFnId<"@acme/api:…">`).
func stringLiterals(declarations map[string]string) map[string]bool {
	literals := map[string]bool{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindStringLiteral || node.Kind == ast.KindNoSubstitutionTemplateLiteral {
			literals[node.Text()] = true
		}
		node.ForEachChild(visit)
		return false
	}
	for rel, text := range declarations {
		// The parser wants an absolute name.
		name := "/" + rel
		parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: name, Path: tspath.Path(name)}, text, core.ScriptKindTS).AsNode().ForEachChild(visit)
	}
	return literals
}

// rangeOf: a range only the workspace understands (`workspace:`, `catalog:`, `link:`, `file:`) becomes ^installed, else "*".
func rangeOf(serverRoot, name string, server serverPackage) string {
	for _, table := range []map[string]string{server.Dependencies, server.PeerDependencies, server.OptionalDependencies, server.DevDependencies} {
		declared, ok := table[name]
		if !ok {
			continue
		}
		if !strings.Contains(declared, ":") {
			return declared
		}
		if installed := installedVersion(serverRoot, name); installed != "" {
			return "^" + installed
		}
		return "*"
	}
	return "*"
}

// installedVersion walks node_modules upward from dir, as node resolves a package.
func installedVersion(dir, name string) string {
	for current := dir; ; current = filepath.Dir(current) {
		if content, err := os.ReadFile(filepath.Join(current, "node_modules", filepath.FromSlash(name), "package.json")); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(content, &pkg) == nil && pkg.Version != "" {
				return pkg.Version
			}
		}
		if filepath.Dir(current) == current {
			return ""
		}
	}
}

// WritePackage replaces outDir, refusing a non-empty one it did not write, so a wrong --out never wipes a project.
func WritePackage(outDir string, files map[string]string) error {
	if entries, err := os.ReadDir(outDir); err == nil && len(entries) > 0 {
		if apitypesmeta.ReadPackage(outDir, osvfs.FS()).MarkerPath == "" {
			return fmt.Errorf("api types: %s is not empty and was not written by `mion api-types`; pick another --out or empty it", outDir)
		}
		if err := os.RemoveAll(outDir); err != nil {
			return fmt.Errorf("api types: clean %s: %w", outDir, err)
		}
	}
	for rel, text := range files {
		target := filepath.Join(outDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("api types: mkdir %s: %w", target, err)
		}
		if err := os.WriteFile(target, []byte(text), 0o644); err != nil {
			return fmt.Errorf("api types: write %s: %w", target, err)
		}
	}
	return nil
}
