package resolver

import (
	"sort"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// addTypeModules (emitMode ts) adds one type module per type id a typed entry names, closing over the ids those
// modules reference, and sets each entry's TypeImports. Type-only imports may cycle, so they never join the deps.
func addTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType) {
	var queue []string
	for _, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn {
			continue
		}
		deps := append(append([]string(nil), entry.Deps...), entry.SoftDeps...)
		entry.TypeImports = typefunctions.TypeRefsIn(entry.Key, deps, entry.ArgsText)
		queue = append(queue, entry.TypeImports...)
	}
	ensureTypeModules(graph, resolve, queue)
}

// ensureTypeModules adds the type module of every queued type id and of every id those modules reference.
// It returns the ids whose type the printer could not spell: their module says `unknown`.
func ensureTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, queue []string) []string {
	printer := convert.NewTypeModulePrinter(resolve)
	spell := func(key string) string {
		typeID, _ := convert.TypeModuleID(key)
		return typefunctions.TypeRef(typeID)
	}
	var unprintable []string
	for len(queue) > 0 {
		typeID := queue[0]
		queue = queue[1:]
		key := entrymodules.TypeDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeText: "unknown"}
		graph.Add(entry)
		node := resolve(typeID)
		if node == nil {
			unprintable = append(unprintable, typeID)
			continue
		}
		entry.TypeDoc = node.TypeName
		text, formatImports, err := printer.TypeModuleText(node)
		if err != nil {
			// A type the printer cannot spell degrades to unknown: the factory still type-checks, only less precisely.
			unprintable = append(unprintable, typeID)
			continue
		}
		for _, refKey := range convert.DeclRefKeys(text) {
			if refID, ok := convert.TypeModuleID(refKey); ok {
				entry.TypeImports = append(entry.TypeImports, refID)
				queue = append(queue, refID)
			}
		}
		entry.TypeText = convert.ReplaceDeclRefs(text, spell)
		entry.FormatImports = formatImports
	}
	return unprintable
}

// addWireModules (emitMode ts) runs on the final graph and feeds no id, hash or deps.
// A non-data type writes no module (its encoder error stops the build); nor does a json override or a type naming one.
func addWireModules(graph entrymodules.Graph, opts typefunctions.RenderOpts) {
	seeds := map[string]bool{}
	for _, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn {
			continue
		}
		if typeID, ok := typefunctions.WireSeed(entry.Key); ok {
			seeds[typeID] = true
		}
	}
	addWireModulesFrom(graph, opts, seeds)
}

// addWireModulesFrom adds the wire module of every seed type id and of every id those modules reference.
func addWireModulesFrom(graph entrymodules.Graph, opts typefunctions.RenderOpts, seeds map[string]bool) {
	queue := make([]string, 0, len(seeds))
	for typeID := range seeds {
		queue = append(queue, typeID)
	}
	sort.Strings(queue)
	printer := typefunctions.NewWirePrinter(opts.RefTable, opts.Facts, convert.TypeModuleWorthy)
	if opts.EmitMode.EmitsStatic() {
		printer = printer.Static()
	}
	for len(queue) > 0 {
		typeID := queue[0]
		queue = queue[1:]
		key := entrymodules.WireDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		node := opts.RefTable[typeID]
		if node == nil {
			continue
		}
		text, refs, _, ok := printer.Text(node, typefunctions.WireExact)
		if !ok {
			continue
		}
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindWireDecl, TypeText: text, TypeImports: refs, TypeDoc: node.TypeName}
		if parseText, parseRefs, _, parseOK := printer.Text(node, typefunctions.WireParse); parseOK {
			entry.ParseText = parseText
			entry.ParseImports = parseRefs
		}
		graph.Add(entry)
		queue = append(queue, refs...)
		queue = append(queue, entry.ParseImports...)
	}
	dropUnresolvedWireModules(graph)
}

// dropUnresolvedWireModules drops modules and `WP_` texts naming a missing module or parse form, until all resolve.
func dropUnresolvedWireModules(graph entrymodules.Graph) {
	for changed := true; changed; {
		changed = false
		for key, entry := range graph {
			if entry.Kind != entrymodules.KindWireDecl {
				continue
			}
			missing := false
			for _, refID := range entry.TypeImports {
				if graph[entrymodules.WireDeclKey(refID)] == nil {
					missing = true
				}
			}
			if missing {
				delete(graph, key)
				changed = true
				continue
			}
			for _, refID := range entry.ParseImports {
				target := graph[entrymodules.WireDeclKey(refID)]
				if entry.ParseText != "" && (target == nil || target.ParseText == "") {
					entry.ParseText, entry.ParseImports = "", nil
					changed = true
					break
				}
			}
		}
	}
}
