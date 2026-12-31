package resolver

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wireResult is cached so the alias checks and emission share one print.
type wireResult struct {
	text    string
	modules []string
	ok      bool
}

// wirePrinter prints one wire form's modules, naming nested modules with one prefix.
type wirePrinter struct {
	resolve func(id string) *reflection.RunType
	text    func(*reflection.RunType) (string, []string, error)
	cache   map[string]wireResult
}

func newWirePrinter(resolve func(id string) *reflection.RunType, text func(*reflection.RunType) (string, []string, error)) *wirePrinter {
	return &wirePrinter{resolve: resolve, text: text, cache: map[string]wireResult{}}
}

func (printer *wirePrinter) print(typeID string) wireResult {
	if cached, done := printer.cache[typeID]; done {
		return cached
	}
	res := wireResult{}
	if node := printer.resolve(typeID); node != nil {
		text, modules, err := printer.text(node)
		res = wireResult{text: text, modules: modules, ok: err == nil}
	}
	printer.cache[typeID] = res
	return res
}

// allReachable runs check over rootID and every module its wire text names, failing on an unprintable one.
func (printer *wirePrinter) allReachable(rootID string, check func(typeID string, wire wireResult) bool) bool {
	visited := map[string]bool{}
	var visit func(typeID string) bool
	visit = func(typeID string) bool {
		if visited[typeID] {
			return true
		}
		visited[typeID] = true
		wire := printer.print(typeID)
		if !wire.ok || !check(typeID, wire) {
			return false
		}
		for _, refID := range wire.modules {
			if !visit(refID) {
				return false
			}
		}
		return true
	}
	return visit(rootID)
}

func (printer *wirePrinter) printable(typeID string) bool {
	return printer.allReachable(typeID, func(string, wireResult) bool { return true })
}

// addTypeModules adds each referenced id's type modules; type-only imports may cycle, so they skip deps.
func addTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, opts typefunctions.RenderOpts) {
	printer := convert.NewTypeModulePrinter(resolve)
	wires := newWirePrinter(resolve, typefunctions.NewCloneWireTypePrinter(resolve, opts, constants.WireTypeRefPrefix).Text)
	compacts := newWirePrinter(resolve, typefunctions.NewCompactWireTypePrinter(resolve, opts, constants.CompactTypeRefPrefix).Text)
	// The alias checks print a wire with the names of the form it may alias, then compare the texts.
	wiresAsValue := newWirePrinter(resolve, typefunctions.NewCloneWireTypePrinter(resolve, opts, constants.TypeRefPrefix).Text)
	compactsAsWire := newWirePrinter(resolve, typefunctions.NewCompactWireTypePrinter(resolve, opts, constants.WireTypeRefPrefix).Text)

	var typeQueue, wireQueue, compactQueue, dataQueue, mockQueue []string
	// Many functions may name one unprintable id.
	unprintable := map[string]bool{}
	report := func(code, typeID string, node *reflection.RunType) {
		if !unprintable[code+typeID] {
			unprintable[code+typeID] = true
			reportUnprintable(code, typeID, node, opts.DiagSink)
		}
	}
	// The rewritten registration call imports the handler module, whatever codecs exist.
	for _, typeID := range slices.Sorted(maps.Keys(opts.ClassRegistrations)) {
		node := resolve(typeID)
		if node == nil {
			continue
		}
		registration := opts.ClassRegistrations[typeID]
		body, names := typefunctions.ClassHandlerModuleBody(node, resolve, registration)
		handler := &entrymodules.Entry{
			Key: entrymodules.ClassHandlerDeclKey(typeID), Kind: entrymodules.KindTypeDecl,
			ModuleBody: body,
		}
		for _, name := range names {
			switch name.Module {
			case codenode.ValueType:
				handler.TypeImports = append(handler.TypeImports, name.ID)
				continue
			case codenode.WireType:
				handler.WireTypeImports = append(handler.WireTypeImports, name.ID)
				continue
			case codenode.ClassData:
				handler.DataTypeImports = append(handler.DataTypeImports, name.ID)
				dataQueue = append(dataQueue, name.ID)
				continue
			case codenode.CompactType, codenode.ClassHandler, codenode.ClassCheck, codenode.MockValues, codenode.RunTypesType:
				// A handler module names none of them.
			}
			panic("unreachable")
		}
		graph.Add(handler)
		typeQueue = append(typeQueue, typeID)
		wireQueue = append(wireQueue, typeID)
	}
	importsWire := func(id string, printer *wirePrinter) bool {
		node := resolve(id)
		if node == nil {
			return false
		}
		if !printer.printable(id) {
			// A mion bug: the function's `W_<id>` / `C_<id>` has no module, so the type check fails.
			report(diagnostics.CodeWireTypeUnprintable, id, node)
			return false
		}
		return true
	}
	for _, entry := range graph {
		if entry.Kind != entrymodules.KindTypeFn {
			continue
		}
		for _, name := range entry.TypeNames {
			id := name.ID
			_, registered := opts.ClassRegistrations[id]
			switch name.Module {
			case codenode.ValueType:
				if resolve(id) != nil {
					entry.TypeImports = append(entry.TypeImports, id)
					typeQueue = append(typeQueue, id)
				}
				continue
			case codenode.WireType:
				if importsWire(id, wires) {
					entry.WireTypeImports = append(entry.WireTypeImports, id)
					wireQueue = append(wireQueue, id)
				}
				continue
			case codenode.CompactType:
				if importsWire(id, compacts) {
					entry.CompactTypeImports = append(entry.CompactTypeImports, id)
					compactQueue = append(compactQueue, id)
				}
				continue
			case codenode.ClassData:
				if registered {
					entry.DataTypeImports = append(entry.DataTypeImports, id)
					dataQueue = append(dataQueue, id)
				}
				continue
			case codenode.ClassHandler:
				if registered {
					entry.HandlerImports = append(entry.HandlerImports, id)
				}
				continue
			case codenode.ClassCheck:
				if registered {
					entry.ClassCheckImports = append(entry.ClassCheckImports, id)
				}
				continue
			case codenode.MockValues:
				if resolve(id) != nil {
					entry.MockValuesImports = append(entry.MockValuesImports, id)
					mockQueue = append(mockQueue, id)
				}
				continue
			case codenode.RunTypesType:
				// The module renderer imports it.
				continue
			}
			panic("unreachable")
		}
	}

	// W_<id> may alias T_<id> only when every reachable wire prints its value type.
	wireEqualsValue := func(rootID string) bool {
		return wiresAsValue.allReachable(rootID, func(typeID string, wire wireResult) bool {
			if _, registered := opts.ClassRegistrations[typeID]; registered {
				// The value type is the class itself, never its wire.
				return false
			}
			valText, _, valErr := printer.TypeModuleText(resolve(typeID))
			return valErr == nil && wire.text == valText
		})
	}

	// C_<id> may alias W_<id> only when every reachable compact prints the clone wire.
	compactEqualsWire := func(rootID string) bool {
		return compactsAsWire.allReachable(rootID, func(typeID string, compact wireResult) bool {
			if _, registered := opts.ClassRegistrations[typeID]; registered {
				return false
			}
			wire := wires.print(typeID)
			return wire.ok && compact.text == wire.text
		})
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
			entry.CompactTypeImports = slices.Sorted(slices.Values(compact.modules))
			compactQueue = append(compactQueue, compact.modules...)
			entry.TypeText = compact.text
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
			wire := wires.print(typeID)
			entry.WireTypeImports = slices.Sorted(slices.Values(wire.modules))
			wireQueue = append(wireQueue, wire.modules...)
			entry.TypeText = wire.text
		}
		graph.Add(entry)
	}

	// The data type is the declared properties as decode restores them, what `deserialize` receives.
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
		text, modules, err := printer.TypeModuleText(node)
		if err != nil {
			continue
		}
		entry.TypeImports = slices.Sorted(slices.Values(modules))
		typeQueue = append(typeQueue, modules...)
		entry.TypeText = text
	}

	mockValues := typefunctions.NewMockValuesPrinter(resolve)
	for len(mockQueue) > 0 {
		typeID := mockQueue[0]
		mockQueue = mockQueue[1:]
		key := entrymodules.MockValuesDeclKey(typeID)
		if graph[key] != nil {
			continue
		}
		node := resolve(typeID)
		text, names := mockValues.Text(node)
		entry := &entrymodules.Entry{Key: key, Kind: entrymodules.KindTypeDecl, TypeDoc: node.TypeName, TypeText: text, TypeNames: names}
		for _, name := range names {
			switch name.Module {
			case codenode.ValueType:
				entry.TypeImports = append(entry.TypeImports, name.ID)
				typeQueue = append(typeQueue, name.ID)
				continue
			case codenode.MockValues:
				entry.MockValuesImports = append(entry.MockValuesImports, name.ID)
				mockQueue = append(mockQueue, name.ID)
				continue
			case codenode.RunTypesType:
				// The module renderer imports it.
				continue
			case codenode.WireType, codenode.CompactType, codenode.ClassData, codenode.ClassHandler, codenode.ClassCheck:
				// Settings are about values, never their wire.
			}
			panic("unreachable")
		}
		slices.Sort(entry.TypeImports)
		slices.Sort(entry.MockValuesImports)
		graph.Add(entry)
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
		text, modules, err := printer.TypeModuleText(node)
		if err != nil {
			// A mion bug: no `t/` module, so `T_<id>` stays unresolved and the type check fails.
			report(diagnostics.CodeValueTypeUnprintable, typeID, node)
			continue
		}
		graph.Add(entry)
		entry.TypeImports = slices.Sorted(slices.Values(modules))
		typeQueue = append(typeQueue, modules...)
		entry.TypeText = text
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
