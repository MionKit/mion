package resolver

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typeModuleOpts carries the session knobs addTypeModules reads.
type typeModuleOpts struct {
	fixedTuples bool
	// scriptc prints a never-encodable node's wire as `null` and reports, instead of loosening, a wire type that still fails.
	scriptc bool
	// provenance (RenderOpts.ProvenanceSites) anchors that report at the sites demanding the entry.
	provenance map[string][]diagnostics.Site
	diagSink   *[]diagnostics.Diagnostic
}

// addTypeModules adds t/<id> and w/<id> modules for referenced ids; type-only imports may cycle, so they skip deps.
func addTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, opts typeModuleOpts) {
	printer := convert.NewTypeModulePrinter(resolve)
	wirePrinter := convert.NewWireTypeModulePrinter(resolve, typefunctions.WireHooksFor(resolve, opts.fixedTuples))
	if opts.scriptc {
		wirePrinter.NonDataAsNull()
	}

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
			for _, refKey := range convert.DeclRefKeys(wire.text) {
				if refID, ok := convert.WireModuleID(refKey); ok {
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

	var typeQueue, wireQueue []string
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
			if wirePrintable(id) {
				entry.WireTypeImports = append(entry.WireTypeImports, id)
				wireQueue = append(wireQueue, id)
			} else {
				// Unprintable wire forms get no `w/` module; their functions keep loose types.
				if opts.scriptc {
					reportUnprintableWire(entry, id, resolve(id), opts)
				}
				for i, arg := range entry.Args {
					entry.Args[i] = typefunctions.StripWireTypeRef(arg, id)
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

	wireEqualsValue := func(rootID string) bool {
		return allWireReachable(rootID, func(typeID string, wire wireResult) bool {
			node := resolve(typeID)
			valText, valFormats, valErr := printer.TypeModuleText(node)
			if valErr != nil || len(valFormats) > 0 {
				return false
			}
			wireAsValue := convert.ReplaceDeclRefs(wire.text, func(key string) string {
				refID, _ := convert.WireModuleID(key)
				return convert.DeclRef(convert.TypeModuleKey(refID))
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
		if wireEqualsValue(typeID) {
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

// reportUnprintableWire warns at the sites demanding entry: under scriptc every wire type prints, so a miss is a bug.
func reportUnprintableWire(entry *entrymodules.Entry, wireID string, node *reflection.RunType, opts typeModuleOpts) {
	if opts.diagSink == nil {
		return
	}
	typeName := wireID
	if node.TypeName != "" {
		typeName = node.TypeName
	}
	site := diagnostics.Site{}
	if sites := opts.provenance[typefunctions.ProvenanceKey(typefunctions.KeyTypeID(entry.Key), entry.FamilyTag)]; len(sites) > 0 {
		site = sites[0]
	}
	*opts.diagSink = append(*opts.diagSink, diagnostics.New(diagnostics.CodeWireTypeUnprintable, site, typeName))
}
