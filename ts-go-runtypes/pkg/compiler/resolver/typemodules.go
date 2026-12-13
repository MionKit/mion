package resolver

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// addTypeModules adds t/<id> and w/<id> modules for referenced ids; type-only imports may cycle, so they skip deps.
func addTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, opts typefunctions.RenderOpts) {
	printer := convert.NewTypeModulePrinter(resolve)
	wireGen := typefunctions.NewCloneWireTypeGen(resolve, opts)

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
		text, err := wireGen.Text(node)
		res := wireResult{text: text, ok: err == nil}
		wireCache[typeID] = res
		return res
	}

	allWireReachable := func(rootID string, check func(typeID string, wire wireResult) bool) bool {
		visiting := map[string]bool{}
		var visit func(typeID string) bool
		visit = func(typeID string) bool {
			if visiting[typeID] {
				return true
			}
			visiting[typeID] = true
			defer delete(visiting, typeID)
			wire := printWire(typeID)
			if !wire.ok || !check(typeID, wire) {
				return false
			}
			for _, refKey := range typeprint.DeclRefKeys(wire.text) {
				if refID, ok := typeprint.WireModuleID(refKey); ok {
					if !visit(refID) {
						return false
					}
				}
			}
			return true
		}
		return visit(rootID)
	}
	wirePrintable := func(typeID string) bool {
		return allWireReachable(typeID, func(string, wireResult) bool { return true })
	}

	var typeQueue, wireQueue, dataQueue []string
	// Each unprintable id is reported once, however many functions name it.
	unprintable := map[string]bool{}
	report := func(code, typeID string, node *reflection.RunType) {
		if !unprintable[code+typeID] {
			unprintable[code+typeID] = true
			reportUnprintable(code, typeID, node, opts.DiagSink)
		}
	}
	// A registered class's handler module is imported by its rewritten registration call, whatever codecs exist.
	for _, typeID := range slices.Sorted(maps.Keys(opts.ClassRegistrations)) {
		node := resolve(typeID)
		if node == nil {
			continue
		}
		registration := opts.ClassRegistrations[typeID]
		handler := &entrymodules.Entry{
			Key: entrymodules.ClassHandlerDeclKey(typeID), Kind: entrymodules.KindTypeDecl,
			TypeImports: []string{typeID},
			ModuleBody:  typefunctions.ClassHandlerModuleBody(node, resolve, registration),
		}
		if registration.HasSerialize {
			handler.WireTypeImports = []string{typeID}
		} else {
			handler.DataTypeImports = []string{typeID}
			dataQueue = append(dataQueue, typeID)
		}
		graph.Add(handler)
		typeQueue = append(typeQueue, typeID)
		wireQueue = append(wireQueue, typeID)
	}
	for _, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn {
			continue
		}
		deps := append(append([]string(nil), entry.Deps...), entry.SoftDeps...)
		argsText := entry.ArgsText()
		for _, id := range typefunctions.ClassHandlerRefsIn(argsText) {
			if _, registered := opts.ClassRegistrations[id]; registered {
				entry.HandlerImports = append(entry.HandlerImports, id)
			}
		}
		for _, id := range typefunctions.ClassDataRefsIn(argsText) {
			if _, registered := opts.ClassRegistrations[id]; registered {
				entry.DataTypeImports = append(entry.DataTypeImports, id)
				dataQueue = append(dataQueue, id)
			}
		}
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
			if !wirePrintable(id) {
				// A mion bug: no `w/` module, so the function's `W_<id>` stays unresolved and the type check fails.
				report(diagnostics.CodeWireTypeUnprintable, id, resolve(id))
				continue
			}
			entry.WireTypeImports = append(entry.WireTypeImports, id)
			wireQueue = append(wireQueue, id)
		}
	}

	spellValue := func(key string) string {
		typeID, _ := typeprint.TypeModuleID(key)
		return typefunctions.TypeRef(typeID)
	}
	spellWire := func(key string) string {
		typeID, _ := typeprint.WireModuleID(key)
		return typefunctions.WireTypeRef(typeID)
	}

	wireEqualsValue := func(rootID string) bool {
		return allWireReachable(rootID, func(typeID string, wire wireResult) bool {
			if _, registered := opts.ClassRegistrations[typeID]; registered {
				// The value type is the class itself, never its wire.
				return false
			}
			node := resolve(typeID)
			valText, valFormats, valErr := printer.TypeModuleText(node)
			if valErr != nil || len(valFormats) > 0 {
				return false
			}
			wireAsValue := typeprint.ReplaceDeclRefs(wire.text, func(key string) string {
				refID, _ := typeprint.WireModuleID(key)
				return typeprint.DeclRef(typeprint.TypeModuleKey(refID))
			})
			return wireAsValue == valText
		})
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
		wire := printWire(typeID)
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeDoc: node.TypeName}
		if registration, registered := opts.ClassRegistrations[typeID]; registered && registration.HasSerialize {
			// The handler owns the wire: what `serialize` returns, `unknown` when that is unreadable.
			entry.TypeText = "unknown"
			if serializeID := registration.SerializeID; serializeID != "" && resolve(serializeID) != nil && wirePrintable(serializeID) {
				entry.WireTypeImports = []string{serializeID}
				entry.TypeText = typefunctions.WireTypeRef(serializeID)
				wireQueue = append(wireQueue, serializeID)
			}
		} else if wireEqualsValue(typeID) {
			entry.TypeImports = []string{typeID}
			entry.TypeText = typefunctions.TypeRef(typeID)
			typeQueue = append(typeQueue, typeID)
		} else {
			for _, refKey := range typeprint.DeclRefKeys(wire.text) {
				if refID, ok := typeprint.WireModuleID(refKey); ok {
					entry.WireTypeImports = append(entry.WireTypeImports, refID)
					wireQueue = append(wireQueue, refID)
				}
			}
			entry.TypeText = typeprint.ReplaceDeclRefs(wire.text, spellWire)
		}
		graph.Add(entry)
	}

	// A registered class's data type: its declared properties as decode restores them, what `deserialize` receives.
	for _, typeID := range dataQueue {
		key := entrymodules.ClassDataDeclKey(typeID)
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
			continue
		}
		for _, refKey := range typeprint.DeclRefKeys(text) {
			if refID, ok := typeprint.TypeModuleID(refKey); ok {
				entry.TypeImports = append(entry.TypeImports, refID)
				typeQueue = append(typeQueue, refID)
			}
		}
		entry.TypeText = typeprint.ReplaceDeclRefs(text, spellValue)
		entry.FormatImports = formatImports
	}

	for len(typeQueue) > 0 {
		typeID := typeQueue[0]
		typeQueue = typeQueue[1:]
		key := entrymodules.TypeDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		node := resolve(typeID)
		if node == nil {
			graph.Add(&entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeText: "unknown"})
			continue
		}
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeDoc: node.TypeName}
		if registration, registered := opts.ClassRegistrations[typeID]; registered {
			entry.TypeText = typefunctions.ClassRef(typeID)
			entry.FormatImports = []string{registration.TypeImport}
			graph.Add(entry)
			continue
		}
		text, formatImports, err := printer.TypeModuleText(node)
		if err != nil {
			// A mion bug: no `t/` module, so `T_<id>` stays unresolved and the type check fails.
			report(diagnostics.CodeValueTypeUnprintable, typeID, node)
			continue
		}
		graph.Add(entry)
		for _, refKey := range typeprint.DeclRefKeys(text) {
			if refID, ok := typeprint.TypeModuleID(refKey); ok {
				entry.TypeImports = append(entry.TypeImports, refID)
				typeQueue = append(typeQueue, refID)
			}
		}
		entry.TypeText = typeprint.ReplaceDeclRefs(text, spellValue)
		entry.FormatImports = formatImports
	}

}

// reportUnprintable reports a type the printer cannot spell (a mion bug), by name or by id when it has none.
func reportUnprintable(code, typeID string, node *reflection.RunType, diagSink *[]diagnostics.Diagnostic) {
	if diagSink == nil {
		return
	}
	// An unnamed type is named by its kind, with the id to find it in the generated modules.
	typeName := typeID
	if node != nil && node.TypeName != "" {
		typeName = node.TypeName
	} else if node != nil {
		typeName = typefunctions.KindTypeName(node) + " " + typeID
	}
	*diagSink = append(*diagSink, diagnostics.New(code, diagnostics.Site{}, typeName))
}
