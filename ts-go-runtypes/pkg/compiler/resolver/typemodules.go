package resolver

import (
	"slices"
	"sort"
	"strings"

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
	ensureTypeModules(graph, resolve, nil, queue)
}

// ensureTypeModules adds the type module of every queued type id and of every id those modules reference.
// It returns the ids whose type the printer could not spell: their module says `unknown`. static is nil outside
// emitMode static.
func ensureTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, static *staticTypeOpts, queue []string) []string {
	printer := convert.NewTypeModulePrinter(resolve)
	var mionClass func(*reflection.RunType) bool
	var fixedForm map[string]bool
	if static != nil {
		printer.Static()
		mionClass, fixedForm = static.mionClass, static.fixedForm
	}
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
		var text string
		var formatImports []string
		var err error
		if mionClass != nil && mionClass(node) {
			text, err = mionClassText(printer, node)
			formatImports = []string{"import type {" + mionClassName(printer, node) + "} from '" + mionCoreModule + "';"}
		} else {
			text, formatImports, err = printer.TypeModuleText(node)
		}
		if err != nil {
			// A type the printer cannot spell degrades to unknown: the factory still type-checks, only less precisely.
			unprintable = append(unprintable, typeID)
			continue
		}
		if fixedForm[typeID] {
			paramsText, paramsErr := fixedFormText(printer, node)
			if paramsErr != nil {
				unprintable = append(unprintable, typeID)
				continue
			}
			text += "\x01" + paramsText
		}
		for _, refKey := range convert.DeclRefKeys(text) {
			if refID, ok := convert.TypeModuleID(refKey); ok {
				entry.TypeImports = append(entry.TypeImports, refID)
				queue = append(queue, refID)
			}
		}
		entry.TypeText = convert.ReplaceDeclRefs(text, spell)
		if dataText, paramsText, found := strings.Cut(entry.TypeText, "\x01"); found {
			entry.TypeText, entry.ParamsTypeText = dataText, paramsText
		}
		entry.FormatImports = formatImports
	}
	return unprintable
}

// staticTypeOpts are the emitMode static rules of the type modules: mionClass names one of mion's own classes
// instead of printing its members, fixedForm are the route params whose module also exports `TP_<id>`.
type staticTypeOpts struct {
	mionClass func(*reflection.RunType) bool
	fixedForm map[string]bool
}

// fixedFormText spells a route params tuple in the fixed form: an optional slot is `X | undefined`, the rest slot
// one array at the end.
func fixedFormText(printer *convert.DeclPrinter, node *reflection.RunType) (string, error) {
	var slots []string
	for _, child := range node.Children {
		member := printer.Resolve(child)
		if member == nil || member.Kind != reflection.KindTupleMember || member.Child == nil {
			continue
		}
		var text string
		if slot := printer.Resolve(member.Child); slot != nil && slot.ID != "" && convert.TypeModuleWorthy(slot) {
			text = convert.DeclRef(convert.TypeModuleKey(slot.ID))
		} else {
			var err error
			if text, _, err = printer.TypeModuleText(member.Child); err != nil {
				return "", err
			}
		}
		switch {
		case slices.Contains(member.Flags, "rest") && strings.ContainsAny(text, "|&=> "):
			text = "(" + text + ")[]"
		case slices.Contains(member.Flags, "rest"):
			text += "[]"
		case member.Optional:
			text += " | undefined"
		}
		slots = append(slots, text)
	}
	return "[" + strings.Join(slots, ", ") + "]", nil
}

// anyRpcErrorName is core's catch-all, `RpcError<string, unknown>`: a static type module names it instead of spelling
// an `unknown` its functions never read, since a static build drops that errorData.
const anyRpcErrorName = "AnyRpcError"

// mionClassName is the name a static type module imports for a mion class: AnyRpcError for the catch-all.
func mionClassName(printer *convert.DeclPrinter, node *reflection.RunType) string {
	if node.ClassRef.Name != "RpcError" || len(node.Arguments) != 2 {
		return node.ClassRef.Name
	}
	errType, errData := printer.Resolve(node.Arguments[0]), printer.Resolve(node.Arguments[1])
	if errType == nil || errType.Kind != reflection.KindString || errData == nil ||
		(errData.Kind != reflection.KindUnknown && errData.Kind != reflection.KindAny) {
		return node.ClassRef.Name
	}
	return anyRpcErrorName
}

// mionClassText spells a mion class by name with its type arguments; a trailing `undefined` is the errorData
// default, so it is left out.
func mionClassText(printer *convert.DeclPrinter, node *reflection.RunType) (string, error) {
	if name := mionClassName(printer, node); name == anyRpcErrorName {
		return name, nil
	}
	arguments := node.Arguments
	for len(arguments) > 0 {
		last := arguments[len(arguments)-1]
		if resolved := printer.Resolve(last); resolved == nil || resolved.Kind != reflection.KindUndefined {
			break
		}
		arguments = arguments[:len(arguments)-1]
	}
	texts := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		text, _, err := printer.TypeModuleText(argument)
		if err != nil {
			return "", err
		}
		texts = append(texts, text)
	}
	if len(texts) == 0 {
		return node.ClassRef.Name, nil
	}
	return node.ClassRef.Name + "<" + strings.Join(texts, ", ") + ">", nil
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
		printer = printer.Static(opts.MionClass)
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
