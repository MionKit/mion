package entrymodules

import (
	"sort"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// StaticEntryModule is the type-only entry a static module imports run-types' shared types from.
const StaticEntryModule = "@mionjs/run-types/static"

// staticRuntimeTypes are the run-types types static text may name, all exported by StaticEntryModule.
var staticRuntimeTypes = []string{"JsonSchema", "RTValidationError", "RTValidationErrorPathSegment"}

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
	var runtimeNames []string
	for _, name := range staticRuntimeTypes {
		if used[name] {
			runtimeNames = append(runtimeNames, name)
		}
	}
	if len(runtimeNames) > 0 {
		out.WriteString("import type {" + strings.Join(runtimeNames, ", ") + "} from " + jsquote.Single(StaticEntryModule) + ";\n")
	}
	for _, line := range entry.StaticValueImports {
		out.WriteString(line + "\n")
	}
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
