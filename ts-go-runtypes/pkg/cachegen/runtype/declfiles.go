// Type-dependency recording: which SOURCE FILES declare the types a call site reflects. No bundler can see
// those edges (`import type` is erased, an ambient `.d.ts` type never had an import edge at all), so without
// this the host is never told to re-transform a file whose injected fn changed shape and keeps serving a
// validator for a type that no longer exists. Recording is per NODE and strictly LOCAL; transitivity comes
// from the per-file scope map (Cache.fileTypeIDs), see DeclFilesForFiles.
// ⚠️ Keyed by wire ID, never by walk: assignID short-circuits on a warm pointer/structural cache, so a
// collector hung off the type WALK would report nothing on exactly the incremental-update path this exists for.
package runtype

import (
	"sort"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
)

// recordDeclFiles notes the source files that declare tsType against its wire id. Idempotent and additive: a
// second call for the same id UNIONS the new files in, two files declaring one shape collapsing to one id
// while editing either must invalidate.
func (cache *Cache) recordDeclFiles(id string, tsType *checker.Type) {
	if id == "" || tsType == nil {
		return
	}
	seen := make(map[string]struct{}, 4)
	for _, existing := range cache.declFiles[id] {
		seen[existing] = struct{}{}
	}
	before := len(seen)

	// The alias symbol first: `type Signup = {...}` is what the user edits, not the object type it names.
	if alias := checker.Type_alias(tsType); alias != nil {
		addSymbolFiles(seen, alias.Symbol())
	}
	addSymbolFiles(seen, tsType.Symbol())
	addEnumValueFiles(seen, cache.typeChecker, tsType.Symbol())
	// Members too: an interface can be MERGED across files (a `.d.ts` augmentation adding a property), where
	// the type's own symbol names one file and the added member's declaration the other, and missing that
	// file is a stale validator.
	if cache.typeChecker != nil {
		for _, property := range cache.typeChecker.GetPropertiesOfType(tsType) {
			addSymbolFiles(seen, property)
		}
	}

	if len(seen) == before {
		return
	}
	files := make([]string, 0, len(seen))
	for file := range seen {
		files = append(files, file)
	}
	sort.Strings(files)
	if cache.declFiles == nil {
		cache.declFiles = make(map[string][]string)
	}
	cache.declFiles[id] = files
}

// recordNested records the files of the types below a known type: assignID returns before it reads them.
func (cache *Cache) recordNested(visited []*checker.Type) {
	cache.recordVisited(visited)
	// A phantom argument can name a new type each time (`interface X<T> {x: Phantom<X<T[]>>}`): each shape is followed once.
	followed := map[string]bool{}
	for len(visited) > 0 {
		related := cache.relatedTypes(visited[0])
		visited = visited[1:]
		for _, relatedType := range related {
			cache.idComputer.ResetDepthExceeded()
			structural, more := cache.idComputer.ComputeVisited(relatedType)
			cache.recordVisited(more)
			if !followed[structural] && !cache.idComputer.DepthExceeded() {
				followed[structural] = true
				visited = append(visited, more...)
			}
		}
	}
	cache.idComputer.ResetDepthExceeded()
}

// recordVisited looks ids up only: a type without one reaches no node.
func (cache *Cache) recordVisited(visited []*checker.Type) {
	for _, written := range visited {
		if _, assigned := cache.byPtr[written]; assigned {
			continue
		}
		if id, known := cache.byStructural[cache.idComputer.ComputedID(written)]; known {
			cache.recordDeclFiles(id, written)
		}
	}
}

// relatedTypes returns the types a node refers to and its id does not hold: alias arguments, bases, implemented interfaces.
func (cache *Cache) relatedTypes(tsType *checker.Type) []*checker.Type {
	var related []*checker.Type
	if alias := checker.Type_alias(tsType); alias != nil && !isBuilderInternalAlias(alias.Symbol(), cache.markerOpts) {
		related = append(related, alias.TypeArguments()...)
	}
	related = append(related, typeid.BaseTypesOf(cache.typeChecker, tsType)...)
	if symbol := tsType.Symbol(); symbol != nil {
		related = append(related, collectImplementsTypes(cache.typeChecker, symbol)...)
	}
	return related
}

// addSymbolFiles adds the file of EVERY declaration of symbol: declaration merging spreads one symbol across
// several files and each is a real dependency.
func addSymbolFiles(into map[string]struct{}, symbol *ast.Symbol) {
	if symbol == nil {
		return
	}
	for _, declaration := range symbol.Declarations {
		sourceFile := ast.GetSourceFileOfNode(declaration)
		if sourceFile == nil {
			continue
		}
		if name := sourceFile.FileName(); name != "" {
			into[name] = struct{}{}
		}
	}
}

// addEnumValueFiles adds the files an enum's values are read from: `enum Size {A = imported}` changes with that const.
func addEnumValueFiles(into map[string]struct{}, typeChecker *checker.Checker, enum *ast.Symbol) {
	if typeChecker == nil || enum == nil || enum.Flags&(ast.SymbolFlagsEnum|ast.SymbolFlagsEnumMember) == 0 {
		return
	}
	followed := map[*ast.Symbol]bool{}
	var followValue func(node *ast.Node) bool
	followDeclarations := func(symbol *ast.Symbol) {
		for _, declaration := range symbol.Declarations {
			values := []*ast.Node{declaration}
			if ast.IsEnumDeclaration(declaration) {
				values = declaration.Members()
			}
			for _, value := range values {
				if (ast.IsEnumMember(value) || ast.IsVariableDeclaration(value)) && value.Initializer() != nil {
					followValue(value.Initializer())
				}
			}
		}
	}
	followValue = func(node *ast.Node) bool {
		if !ast.IsIdentifier(node) {
			return node.ForEachChild(followValue)
		}
		// Import by import: an edit to a file that only passes the const on can change the value too.
		for symbol := typeChecker.GetSymbolAtLocation(node); symbol != nil && !followed[symbol]; {
			followed[symbol] = true
			addSymbolFiles(into, symbol)
			if symbol.Flags&ast.SymbolFlagsAlias == 0 {
				followDeclarations(symbol)
				break
			}
			symbol = checker.Checker_getImmediateAliasedSymbol(typeChecker, symbol)
		}
		return false
	}
	followDeclarations(enum)
}

// DeclFilesForFiles returns the sorted, deduplicated source files declaring any type transitively reached from
// the call sites in `files`, the type-dependency set a host declares to its bundler. nil means "unknown", NOT
// "no dependencies": callers MUST fall back to coarse invalidation, since over-invalidating costs milliseconds
// and under-invalidating ships a validator for a type that no longer exists.
func (cache *Cache) DeclFilesForFiles(files []string) []string {
	ids := cache.IDsForUnion(files)
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		for _, file := range cache.declFiles[id] {
			seen[file] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for file := range seen {
		out = append(out, file)
	}
	sort.Strings(out)
	return out
}
