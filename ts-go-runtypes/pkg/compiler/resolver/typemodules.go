package resolver

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// addTypeModules (emitMode ts) adds one value type module (`t/<id>`) and one JSON wire type module (`w/<id>`) per
// referenced type id, closing over referenced ids. Type-only imports may cycle, so they never join the deps.
func addTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, fixedTuples bool) {
	printer := convert.NewTypeModulePrinter(resolve)
	wirePrinter := convert.NewWireTypeModulePrinter(resolve, typefunctions.WireHooksFor(resolve, fixedTuples))

	// wireResult caches each node's printed wire text so wireEqualsValue and emission share one print.
	type wireResult struct {
		text string
		ok   bool
	}
	wireCache := map[string]wireResult{}
	printWire := func(typeID string) wireResult {
		if cached, done := wireCache[typeID]; done {
			return cached
		}
		node := resolve(typeID)
		if node == nil {
			wireCache[typeID] = wireResult{}
			return wireResult{}
		}
		text, _, err := wirePrinter.TypeModuleText(node)
		res := wireResult{text: text, ok: err == nil}
		wireCache[typeID] = res
		return res
	}

	var typeQueue, wireQueue []string
	// wirePrintable reports whether typeID and every wire module it references can be printed.
	var wirePrintable func(typeID string, visiting map[string]bool) bool
	wirePrintable = func(typeID string, visiting map[string]bool) bool {
		if visiting[typeID] {
			return true
		}
		visiting[typeID] = true
		defer delete(visiting, typeID)
		wire := printWire(typeID)
		if !wire.ok {
			return false
		}
		for _, refKey := range convert.DeclRefKeys(wire.text) {
			if refID, ok := convert.WireModuleID(refKey); ok {
				if !wirePrintable(refID, visiting) {
					return false
				}
			}
		}
		return true
	}

	for _, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn {
			continue
		}
		deps := append(append([]string(nil), entry.Deps...), entry.SoftDeps...)
		argsText := entry.ArgsText()
		for _, id := range typefunctions.TypeRefsIn(entry.Key, deps, argsText) {
			if resolve(id) != nil {
				entry.TypeImports = append(entry.TypeImports, id)
				typeQueue = append(typeQueue, id)
			}
		}
		for _, id := range typefunctions.WireTypeRefsIn(argsText) {
			if resolve(id) == nil {
				continue
			}
			if wirePrintable(id, map[string]bool{}) {
				entry.WireTypeImports = append(entry.WireTypeImports, id)
				wireQueue = append(wireQueue, id)
			} else {
				// Unprintable wire forms get no `w/` module; their functions keep loose types.
				wireName := typefunctions.WireTypeRef(id)
				for i, arg := range entry.Args {
					if strings.Contains(arg, wireName) {
						arg = strings.ReplaceAll(arg, " as "+wireName, "")
						arg = strings.ReplaceAll(arg, wireName, "unknown")
						entry.Args[i] = arg
					}
				}
			}
		}
	}

	spellValue := func(key string) string {
		typeID, _ := convert.TypeModuleID(key)
		return typefunctions.TypeRef(typeID)
	}
	spellWire := func(key string) string {
		typeID, _ := convert.WireModuleID(key)
		return typefunctions.WireTypeRef(typeID)
	}

	// wireEqualsValue reports whether typeID's JSON wire form is identical to its value form across all reachable refs.
	var wireEqualsValue func(typeID string, visiting map[string]bool) bool
	wireEqualsValue = func(typeID string, visiting map[string]bool) bool {
		if visiting[typeID] {
			return true
		}
		visiting[typeID] = true
		defer delete(visiting, typeID)
		wire := printWire(typeID)
		if !wire.ok {
			return false
		}
		node := resolve(typeID)
		valText, valFormats, valErr := printer.TypeModuleText(node)
		if valErr != nil || len(valFormats) > 0 {
			return false
		}
		wireAsValue := convert.ReplaceDeclRefs(wire.text, func(key string) string {
			refID, _ := convert.WireModuleID(key)
			return convert.DeclRef(convert.TypeModuleKey(refID))
		})
		if wireAsValue != valText {
			return false
		}
		for _, refKey := range convert.DeclRefKeys(wire.text) {
			if refID, ok := convert.WireModuleID(refKey); ok {
				if !wireEqualsValue(refID, visiting) {
					return false
				}
			}
		}
		return true
	}

	for len(wireQueue) > 0 {
		typeID := wireQueue[0]
		wireQueue = wireQueue[1:]
		key := entrymodules.WireTypeDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		node := resolve(typeID)
		if node == nil {
			continue
		}
		if !wirePrintable(typeID, map[string]bool{}) {
			// Unprintable wire forms get no `w/` module; their functions keep loose types.
			continue
		}
		wire := printWire(typeID)
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeDoc: node.TypeName}
		if wireEqualsValue(typeID, map[string]bool{}) {
			entry.TypeImports = []string{typeID}
			entry.TypeText = typefunctions.TypeRef(typeID)
			typeQueue = append(typeQueue, typeID)
		} else {
			for _, refKey := range convert.DeclRefKeys(wire.text) {
				if refID, ok := convert.WireModuleID(refKey); ok {
					entry.WireTypeImports = append(entry.WireTypeImports, refID)
					wireQueue = append(wireQueue, refID)
				}
			}
			entry.TypeText = convert.ReplaceDeclRefs(wire.text, spellWire)
		}
		graph.Add(entry)
	}

	for len(typeQueue) > 0 {
		typeID := typeQueue[0]
		typeQueue = typeQueue[1:]
		key := entrymodules.TypeDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeText: "unknown"}
		graph.Add(entry)
		node := resolve(typeID)
		if node == nil {
			continue
		}
		entry.TypeDoc = node.TypeName
		text, formatImports, err := printer.TypeModuleText(node)
		if err != nil {
			// A type the printer cannot spell degrades to unknown: the factory still type-checks, only less precisely.
			continue
		}
		for _, refKey := range convert.DeclRefKeys(text) {
			if refID, ok := convert.TypeModuleID(refKey); ok {
				entry.TypeImports = append(entry.TypeImports, refID)
				typeQueue = append(typeQueue, refID)
			}
		}
		entry.TypeText = convert.ReplaceDeclRefs(text, spellValue)
		entry.FormatImports = formatImports
	}
}
