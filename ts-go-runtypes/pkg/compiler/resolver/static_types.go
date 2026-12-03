package resolver

import (
	"regexp"
	"slices"
	"sort"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// staticTypeRefRE finds the type names static text spells: `T_`, `TP_`, `W_`, `WP_` plus a type id, standing alone.
var staticTypeRefRE = regexp.MustCompile(`(?:^|[^A-Za-z0-9_$])((?:TP|T|WP|W)_[A-Za-z0-9]+)`)

// staticTypeRefs lists the type names text spells, sorted and deduped.
func staticTypeRefs(text string) []string {
	var names []string
	for _, match := range staticTypeRefRE.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	sort.Strings(names)
	return slices.Compact(names)
}

// staticTypeText spells a node's data type for a static annotation: `T_<id>` for a module worthy node, the
// printed type otherwise. Nil unless emitMode static. A fresh printer per call: families render concurrently.
func (sess *Session) staticTypeText() func(*reflection.RunType) string {
	if !sess.opts.EmitMode.EmitsStatic() {
		return nil
	}
	resolve := sess.cache.NodeByID
	return func(node *reflection.RunType) string {
		if node == nil {
			return "never"
		}
		if node.ID != "" && convert.TypeModuleWorthy(node) {
			return typefunctions.TypeRef(node.ID)
		}
		text, _, err := convert.NewTypeModulePrinter(resolve).TypeModuleText(node)
		if err != nil {
			if node.ID != "" {
				return typefunctions.TypeRef(node.ID)
			}
			return "never"
		}
		return convert.ReplaceDeclRefs(text, func(key string) string {
			typeID, _ := convert.TypeModuleID(key)
			return typefunctions.TypeRef(typeID)
		})
	}
}

// addStaticTypeModules (emitMode static) gives every static module the type and wire modules its text names.
func addStaticTypeModules(graph entrymodules.Graph, resolve func(id string) *reflection.RunType, opts typefunctions.RenderOpts) []string {
	var typeIDs []string
	wireSeeds := map[string]bool{}
	for _, entry := range graph {
		if !entry.Static {
			continue
		}
		entry.StaticTypeRefs = staticTypeRefs(entry.ArgsText)
		for _, name := range entry.StaticTypeRefs {
			key := entrymodules.StaticTypeModuleKey(name)
			if typeID, ok := cutDir(key, constants.TypeModuleDir); ok {
				typeIDs = append(typeIDs, typeID)
			} else if typeID, ok := cutDir(key, constants.WireModuleDir); ok {
				wireSeeds[typeID] = true
			}
		}
	}
	sort.Strings(typeIDs)
	unprintable := ensureTypeModules(graph, resolve, slices.Compact(typeIDs))
	addWireModulesFrom(graph, opts, wireSeeds)
	return unprintable
}

func cutDir(key, dir string) (string, bool) {
	if len(key) > len(dir)+1 && key[:len(dir)+1] == dir+"/" {
		return key[len(dir)+1:], true
	}
	return "", false
}

// reportStaticRefusals stops a static build on what has no static form there: a refused pure function a type
// function module reaches, and each demanded entry that was dropped, which other modes stub with an identity.
func (sess *Session) reportStaticRefusals(graph entrymodules.Graph, sites []protocol.Site, diagSink *[]diagnostics.Diagnostic) {
	if diagSink == nil {
		return
	}
	for _, entry := range graph.StaticRefusals() {
		*diagSink = append(*diagSink, diagnostics.New(entry.StaticRefusal.Code, diagnostics.Site{}, entry.StaticRefusal.Args...))
	}
	reported := map[string]bool{}
	for _, site := range sites {
		if site.ID == "" {
			continue
		}
		fnIds := site.FnIds
		if len(fnIds) == 0 {
			fnIds = []string{site.FnId}
		}
		for _, fnId := range fnIds {
			key := fnId + "_" + site.ID
			entry := graph[key]
			if fnId == "" || entry == nil || entry.Kind != entrymodules.KindMissing || reported[key+site.File] {
				continue
			}
			reported[key+site.File] = true
			diagSite := diagnostics.Site{FilePath: site.File}
			if sourceFile, err := sess.sourceFile(site.File); err == nil && sourceFile != nil {
				diagSite.StartLine, diagSite.StartCol = textpos.LineCol(sourceFile, site.Pos)
			}
			*diagSink = append(*diagSink, diagnostics.New(diagnostics.CodeMarkerStaticEntryMissing, diagSite, key))
		}
	}
}
