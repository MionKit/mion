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

// wireResult is one node's printed wire text, cached so the alias checks and emission share one print.
type wireResult struct {
	text string
	ok   bool
}

// wirePrinter prints one wire form's modules: the clone `w:` or the compact `c:` placeholders.
type wirePrinter struct {
	resolve  func(id string) *reflection.RunType
	text     func(*reflection.RunType) (string, error)
	moduleID func(key string) (string, bool)
	cache    map[string]wireResult
}

func (printer *wirePrinter) print(typeID string) wireResult {
	if cached, done := printer.cache[typeID]; done {
		return cached
	}
	res := wireResult{}
	if node := printer.resolve(typeID); node != nil {
		text, err := printer.text(node)
		res = wireResult{text: text, ok: err == nil}
	}
	printer.cache[typeID] = res
	return res
}

// allReachable runs check over rootID and every module its wire text names, failing on an unprintable one.
func (printer *wirePrinter) allReachable(rootID string, check func(typeID string, wire wireResult) bool) bool {
	visiting := map[string]bool{}
	var visit func(typeID string) bool
	visit = func(typeID string) bool {
		if visiting[typeID] {
			return true
		}
		visiting[typeID] = true
		defer delete(visiting, typeID)
		wire := printer.print(typeID)
		if !wire.ok || !check(typeID, wire) {
			return false
		}
		for _, refKey := range typeprint.DeclRefKeys(wire.text) {
			if refID, ok := printer.moduleID(refKey); ok {
				if !visit(refID) {
					return false
				}
			}
		}
		return true
	}
	return visit(rootID)
}

func (printer *wirePrinter) printable(typeID string) bool {
	return printer.allReachable(typeID, func(string, wireResult) bool { return true })
}

// addTypeModules adds t/<id>, w/<id> and c/<id> modules for referenced ids; type-only imports may cycle, so they skip deps.
func addTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, opts typefunctions.RenderOpts) {
	// tuple-branded-string-members: typed T_<id> modules print plain types, with no brand or metadata.
	printer := convert.NewTypeModulePrinter(resolve, opts.Profile.BareTypeModules())
	wires := &wirePrinter{resolve: resolve, text: typefunctions.NewCloneWireTypeGen(resolve, opts).Text,
		moduleID: typeprint.WireModuleID, cache: map[string]wireResult{}}
	compacts := &wirePrinter{resolve: resolve, text: typefunctions.NewCompactWireTypeGen(resolve, opts).Text,
		moduleID: typeprint.CompactModuleID, cache: map[string]wireResult{}}

	var typeQueue, wireQueue, compactQueue, dataQueue []string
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
			if !wires.printable(id) {
				// A mion bug: no `w/` module, so the function's `W_<id>` stays unresolved and the type check fails.
				report(diagnostics.CodeWireTypeUnprintable, id, resolve(id))
				continue
			}
			entry.WireTypeImports = append(entry.WireTypeImports, id)
			wireQueue = append(wireQueue, id)
		}
		for _, id := range typefunctions.CompactTypeRefsIn(argsText) {
			if resolve(id) == nil {
				continue
			}
			if !compacts.printable(id) {
				// A mion bug: no `c/` module, so the function's `C_<id>` stays unresolved and the type check fails.
				report(diagnostics.CodeWireTypeUnprintable, id, resolve(id))
				continue
			}
			entry.CompactTypeImports = append(entry.CompactTypeImports, id)
			compactQueue = append(compactQueue, id)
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
		return wires.allReachable(rootID, func(typeID string, wire wireResult) bool {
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

	// compactEqualsWire: every compact module reachable from rootID prints the clone wire, so C_<id> = W_<id>.
	compactEqualsWire := func(rootID string) bool {
		return compacts.allReachable(rootID, func(typeID string, compact wireResult) bool {
			if _, registered := opts.ClassRegistrations[typeID]; registered {
				return false
			}
			wire := wires.print(typeID)
			compactAsWire := typeprint.ReplaceDeclRefs(compact.text, func(key string) string {
				refID, _ := typeprint.CompactModuleID(key)
				return typeprint.DeclRef(typeprint.WireModuleKey(refID))
			})
			return wire.ok && compactAsWire == wire.text
		})
	}
	spellCompact := func(key string) string {
		typeID, _ := typeprint.CompactModuleID(key)
		return typefunctions.CompactTypeRef(typeID)
	}
	for len(compactQueue) > 0 {
		typeID := compactQueue[0]
		compactQueue = compactQueue[1:]
		key := entrymodules.CompactTypeDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		node := resolve(typeID)
		if node == nil {
			continue
		}
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeDoc: node.TypeName}
		if _, serialized := opts.ClassWires[typeID]; serialized || compactEqualsWire(typeID) {
			// A handler's `serialize` owns the wire in both forms; an equal print reuses the clone module.
			entry.WireTypeImports = []string{typeID}
			entry.TypeText = typefunctions.WireTypeRef(typeID)
			wireQueue = append(wireQueue, typeID)
		} else {
			compact := compacts.print(typeID)
			for _, refKey := range typeprint.DeclRefKeys(compact.text) {
				if refID, ok := typeprint.CompactModuleID(refKey); ok {
					entry.CompactTypeImports = append(entry.CompactTypeImports, refID)
					compactQueue = append(compactQueue, refID)
				}
			}
			entry.TypeText = typeprint.ReplaceDeclRefs(compact.text, spellCompact)
		}
		graph.Add(entry)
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
		wire := wires.print(typeID)
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeDoc: node.TypeName}
		if serializeID, serialized := opts.ClassWires[typeID]; serialized {
			// The handler owns the wire: the `W` its registration states, `any` when that can't be printed.
			entry.TypeText = "any"
			if serializeID != "" && resolve(serializeID) != nil && wires.printable(serializeID) {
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
