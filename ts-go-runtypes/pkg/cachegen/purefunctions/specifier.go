package purefunctions

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
)

// isProjectFile: file belongs to the package being built, so a generated module imports it by path. A served
// package's own files never are: a consumer reaches them through the package's public entries.
func (ctx *resolveCtx) isProjectFile(file string) bool {
	if ctx.served {
		return false
	}
	if ctx.projectRoot == "" {
		ctx.projectRoot = ctx.markerOpts.Cwd
		if ctx.projectRoot == "" {
			return !strings.Contains(file, "/node_modules/")
		}
		if _, root := marker.PackageOfFile(tspath.CombinePaths(ctx.markerOpts.Cwd, "package.json"), ctx.markerOpts.FS); root != "" {
			ctx.projectRoot = root
		}
	}
	rel, inside := strings.CutPrefix(file, strings.TrimSuffix(ctx.projectRoot, "/")+"/")
	return (inside || ctx.projectRoot == "") && !strings.Contains("/"+rel, "/node_modules/")
}

// publicSpecifier is `<package>` or `<package>/<subpath>` whose entry exports exportName from file (empty: file
// itself is the entry), empty when no entry the package.json `exports` lists does. An entry is read through its
// TypeScript source condition, the one a mion package ships beside its build.
func (ctx *resolveCtx) publicSpecifier(file, exportName string) string {
	key := file + "#" + exportName
	if spec, ok := ctx.publicSpecs[key]; ok {
		return spec
	}
	spec := ""
	name, root := marker.PackageOfFile(file, ctx.markerOpts.FS)
	if name != "" {
		for _, entry := range ctx.packageEntries(root) {
			if ctx.reaches(entry.file, file, exportName, map[string]bool{}) {
				spec = name + strings.TrimPrefix(entry.subpath, ".")
				break
			}
		}
	}
	ctx.publicSpecs[key] = spec
	return spec
}

// packageEntry is one `exports` subpath and the TypeScript file it resolves to.
type packageEntry struct {
	subpath string
	file    string
}

// packageEntries lists root's `exports` subpaths with a TypeScript file, `.` first; patterns are skipped.
func (ctx *resolveCtx) packageEntries(root string) []packageEntry {
	text, ok := ctx.readFile(tspath.CombinePaths(root, "package.json"))
	if !ok {
		return nil
	}
	var manifest struct {
		Exports json.RawMessage `json:"exports"`
	}
	if json.Unmarshal([]byte(text), &manifest) != nil || len(manifest.Exports) == 0 {
		return nil
	}
	var exports any
	if json.Unmarshal(manifest.Exports, &exports) != nil {
		return nil
	}
	subpaths, ok := exports.(map[string]any)
	if !ok || !hasSubpathKeys(subpaths) {
		subpaths = map[string]any{".": exports}
	}
	var entries []packageEntry
	for subpath, target := range subpaths {
		if strings.Contains(subpath, "*") {
			continue
		}
		if file := sourceTarget(target); file != "" {
			entries = append(entries, packageEntry{subpath: subpath, file: tspath.ResolvePath(root, file)})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].subpath < entries[j].subpath })
	return entries
}

func hasSubpathKeys(exports map[string]any) bool {
	for key := range exports {
		if strings.HasPrefix(key, ".") {
			return true
		}
	}
	return false
}

// sourceTarget is the file a conditions object resolves to for reading types: its first TypeScript source,
// `source` first, else its first declaration file.
func sourceTarget(target any) string {
	if file := conditionTarget(target, isTypeScriptSource); file != "" {
		return file
	}
	return conditionTarget(target, isDeclarationFile)
}

func conditionTarget(target any, accepts func(string) bool) string {
	switch value := target.(type) {
	case string:
		if accepts(value) {
			return value
		}
	case map[string]any:
		if file := conditionTarget(value["source"], accepts); file != "" {
			return file
		}
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if file := conditionTarget(value[key], accepts); file != "" {
				return file
			}
		}
	}
	return ""
}

func hasTypeScriptExtension(path string) bool {
	return strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".tsx") || strings.HasSuffix(path, ".mts") ||
		strings.HasSuffix(path, ".cts")
}

func isTypeScriptSource(path string) bool {
	return hasTypeScriptExtension(path) && !isDeclarationFile(path)
}

func isDeclarationFile(path string) bool {
	return strings.HasSuffix(path, ".d.ts") || strings.HasSuffix(path, ".d.mts") || strings.HasSuffix(path, ".d.cts")
}

// reaches: entry exports name from target, itself or through relative `export … from` statements.
func (ctx *resolveCtx) reaches(entry, target, name string, seen map[string]bool) bool {
	if entry == target {
		return true
	}
	if seen[entry] || name == "" {
		return false
	}
	seen[entry] = true
	sourceFile := ctx.parsedFile(entry)
	if sourceFile == nil {
		return false
	}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindExportDeclaration {
			continue
		}
		exportDecl := statement.AsExportDeclaration()
		local := reexportedName(exportDecl, name)
		if local == "" {
			continue
		}
		spec := ""
		if exportDecl.ModuleSpecifier == nil {
			// `export {X}` of an imported X: follow the import.
			spec, local = importOf(sourceFile, local)
		} else if ast.IsStringLiteral(exportDecl.ModuleSpecifier) {
			spec = exportDecl.ModuleSpecifier.Text()
		}
		if next := ctx.resolveRelative(entry, spec); next != "" && ctx.reaches(next, target, local, seen) {
			return true
		}
	}
	return false
}

// importOf is the module and exported name of the named import sourceFile binds to local, empty when none does.
func importOf(sourceFile *ast.SourceFile, local string) (string, string) {
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		importDecl := statement.AsImportDeclaration()
		clause := importDecl.ImportClause
		if clause == nil || !ast.IsStringLiteral(importDecl.ModuleSpecifier) {
			continue
		}
		bindings := clause.AsImportClause().NamedBindings
		if bindings == nil || bindings.Kind != ast.KindNamedImports {
			continue
		}
		for _, element := range bindings.AsNamedImports().Elements.Nodes {
			specifier := element.AsImportSpecifier()
			if specifier.Name().Text() != local {
				continue
			}
			if specifier.PropertyName != nil {
				return importDecl.ModuleSpecifier.Text(), specifier.PropertyName.Text()
			}
			return importDecl.ModuleSpecifier.Text(), local
		}
	}
	return "", ""
}

// reexportedName is the name an `export … from` takes from its module to export as name, empty when it does not.
func reexportedName(exportDecl *ast.ExportDeclaration, name string) string {
	if exportDecl.ExportClause == nil {
		return name
	}
	if exportDecl.ExportClause.Kind != ast.KindNamedExports {
		return ""
	}
	for _, element := range exportDecl.ExportClause.AsNamedExports().Elements.Nodes {
		specifier := element.AsExportSpecifier()
		if specifier.Name().Text() != name {
			continue
		}
		if specifier.PropertyName != nil {
			return specifier.PropertyName.Text()
		}
		return name
	}
	return ""
}

// resolveRelative resolves a relative specifier the way TypeScript does for types: the file as written, a `.js` /
// `.mjs` / `.cjs` file's source or declaration, no extension, or a directory's index.
func (ctx *resolveCtx) resolveRelative(from, spec string) string {
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") {
		return ""
	}
	base := tspath.ResolvePath(tspath.GetDirectoryPath(from), spec)
	candidates := []string{base}
	for js, forms := range map[string][]string{".js": {".ts", ".tsx", ".d.ts"}, ".mjs": {".mts", ".d.mts"}, ".cjs": {".cts", ".d.cts"}} {
		if stem, ok := strings.CutSuffix(base, js); ok {
			for _, form := range forms {
				candidates = append(candidates, stem+form)
			}
		}
	}
	for _, form := range []string{".ts", ".tsx", ".d.ts", "/index.ts", "/index.tsx", "/index.d.ts"} {
		candidates = append(candidates, base+form)
	}
	for _, candidate := range candidates {
		if hasTypeScriptExtension(candidate) {
			if _, ok := ctx.readFile(candidate); ok {
				return candidate
			}
		}
	}
	return ""
}

func (ctx *resolveCtx) parsedFile(path string) *ast.SourceFile {
	if sourceFile, ok := ctx.parsed[path]; ok {
		return sourceFile
	}
	var sourceFile *ast.SourceFile
	if text, ok := ctx.readFile(path); ok {
		sourceFile = parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, text, core.ScriptKindTS)
	}
	ctx.parsed[path] = sourceFile
	return sourceFile
}

func (ctx *resolveCtx) readFile(path string) (string, bool) {
	if ctx.markerOpts.FS != nil {
		return ctx.markerOpts.FS.ReadFile(path)
	}
	data, err := os.ReadFile(path)
	return string(data), err == nil
}
