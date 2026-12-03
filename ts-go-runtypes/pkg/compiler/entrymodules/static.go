package entrymodules

import (
	"regexp"
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// StaticEntryModule is the type-only entry a static module imports run-types' shared types from.
const StaticEntryModule = "@mionjs/run-types/static"

// StaticRuntimeTypes are the run-types types static text may name, all exported by StaticEntryModule.
var StaticRuntimeTypes = []string{"JsonSchema", "RTValidationError", "RTValidationErrorPathSegment"}

// StaticCoreModule declares mion's own data classes, the one value import a static function module may have.
const StaticCoreModule = "@mionjs/core"

// StaticCoreClasses are the classes static text builds or tests with `instanceof`; StaticCoreTypes the types it
// names, all exported by StaticCoreModule.
var (
	StaticCoreClasses = []string{"FatalError", "HeadersSubset", "RpcError", "TypedError"}
	StaticCoreTypes   = []string{"RpcErrorWithPublic", "TypedErrorParams"}
)

// staticFormatNamespaces are the run-types format namespaces a static type text may spell (`TF.String<…>`), each
// imported type-only under the name the type printer uses.
var staticFormatNamespaces = []struct {
	name, module string
	use          *regexp.Regexp
}{
	{"TF", "@mionjs/run-types/formats", regexp.MustCompile(`\bTF\.`)},
	{"TFT", "@mionjs/run-types/formats/temporal", regexp.MustCompile(`\bTFT\.`)},
}

// staticCoreUseRE finds the core names static text uses as code, never a word inside a message string.
var staticCoreUseRE = regexp.MustCompile(`\bnew (\w+)\(|\binstanceof (\w+)\b|\b(\w+)<`)

// renderStaticModule writes an emitMode static module: value imports of its deps by binding, type-only imports of
// the type and wire names its text spells, then the body, which exports one plain function.
func renderStaticModule(graph Graph, entry *Entry, order levels, groupOf map[string]string) (string, error) {
	deps, err := directDeps(graph, entry, order)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	used := map[string]bool{}
	for _, name := range identifierRE.FindAllString(entry.ArgsText, -1) {
		used[name] = true
	}
	writeUsedImport(&out, "import type", StaticRuntimeTypes, used, StaticEntryModule)
	for _, namespace := range staticFormatNamespaces {
		if namespace.use.MatchString(entry.ArgsText) {
			out.WriteString("import type * as " + namespace.name + " from " + jsquote.Single(namespace.module) + ";\n")
		}
	}
	coreUsed := map[string]bool{}
	for _, match := range staticCoreUseRE.FindAllStringSubmatch(entry.ArgsText, -1) {
		coreUsed[match[1]+match[2]+match[3]] = true
	}
	writeUsedImport(&out, "import type", StaticCoreTypes, coreUsed, StaticCoreModule)
	writeUsedImport(&out, "import", StaticCoreClasses, coreUsed, StaticCoreModule)
	imported := map[string]bool{}
	for _, key := range deps {
		// A dep the body never calls (an elided identity) is not imported: an unused import fails noUnusedLocals.
		if used[ExportName(graph[key])] {
			depBinding(graph, key, "", groupOf, &out, imported)
		}
	}
	out.WriteString(StaticTypeImportLines(entry.StaticTypeRefs))
	out.WriteString(entry.ArgsText)
	if !strings.HasSuffix(entry.ArgsText, "\n") {
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// StaticTypeImportLines imports each named type type-only from its module: `T_` / `TP_` from `t/<id>`, `W_` /
// `WP_` from `w/<id>`, one line per module, sorted.
func StaticTypeImportLines(names []string) string {
	byModule := map[string][]string{}
	for _, name := range names {
		key := StaticTypeModuleKey(name)
		if key == "" {
			continue
		}
		byModule[key] = append(byModule[key], name)
	}
	keys := make([]string, 0, len(byModule))
	for key := range byModule {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var lines strings.Builder
	for _, key := range keys {
		names := byModule[key]
		sort.Strings(names)
		names = compactStrings(names)
		lines.WriteString("import type {" + strings.Join(names, ", ") + "} from " + jsquote.Single(ImportSpecifier(key)) + ";\n")
	}
	return lines.String()
}

// StaticTypeModuleKey is the module key a static type name lives in, empty for any other name.
func StaticTypeModuleKey(name string) string {
	for _, prefix := range []string{constants.WireParseRefPrefix, constants.WireRefPrefix} {
		if id, ok := strings.CutPrefix(name, prefix); ok && id != "" {
			return WireDeclKey(id)
		}
	}
	for _, prefix := range []string{constants.TypeParamsRefPrefix, constants.TypeRefPrefix} {
		if id, ok := strings.CutPrefix(name, prefix); ok && id != "" {
			return TypeDeclKey(id)
		}
	}
	return ""
}

func compactStrings(sorted []string) []string {
	out := sorted[:0]
	for index, name := range sorted {
		if index == 0 || name != sorted[index-1] {
			out = append(out, name)
		}
	}
	return out
}

// StaticRefusals are the refused entries a type function module reaches, sorted by key: an unreached one (a pure
// function the program registers but no static module calls) stops nothing.
func (graph Graph) StaticRefusals() []*Entry {
	reached := map[string]bool{}
	var visit func(key string)
	visit = func(key string) {
		entry := graph[key]
		if entry == nil || reached[key] {
			return
		}
		reached[key] = true
		for _, dep := range entry.allDeps() {
			visit(dep)
		}
	}
	for key, entry := range graph {
		if entry.Kind != KindPureFn {
			visit(key)
		}
	}
	var out []*Entry
	for key := range reached {
		if graph[key].StaticRefusal != nil {
			out = append(out, graph[key])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// writeUsedImport writes one import line of the names text uses, none when it uses none.
func writeUsedImport(out *strings.Builder, keyword string, names []string, used map[string]bool, module string) {
	var picked []string
	for _, name := range names {
		if used[name] {
			picked = append(picked, name)
		}
	}
	if len(picked) > 0 {
		out.WriteString(keyword + " {" + strings.Join(picked, ", ") + "} from " + jsquote.Single(module) + ";\n")
	}
}
