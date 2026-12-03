package resolver

import (
	"regexp"
	"slices"
	"sort"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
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
		text, imports, err := convert.NewTypeModulePrinter(resolve).Static().TypeModuleText(node)
		// Text that needs an import (a format's `TypeFormat`) is named by its own type module, which carries it.
		if node.ID != "" && (err != nil || len(imports) > 0) {
			return typefunctions.TypeRef(node.ID)
		}
		if err != nil {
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
	unprintable := ensureTypeModules(graph, resolve, &staticTypeOpts{mionClass: opts.MionClass, fixedForm: opts.FixedFormParams}, slices.Compact(typeIDs))
	addWireModulesFrom(graph, opts, wireSeeds)
	return unprintable
}

func cutDir(key, dir string) (string, bool) {
	if len(key) > len(dir)+1 && key[:len(dir)+1] == dir+"/" {
		return key[len(dir)+1:], true
	}
	return "", false
}

// staticDataDiagnostics reports, at each function site, the data its type holds that a static build refuses.
func (sess *Session) staticDataDiagnostics(sites []protocol.Site, rtOpts typefunctions.RenderOpts) []diagnostics.Diagnostic {
	var diags []diagnostics.Diagnostic
	findingsByID := map[string][]diskcache.CachedDiagnostic{}
	for _, site := range sites {
		if site.ID == "" || site.FnId == "" {
			continue
		}
		rootParams := rootParamsSite(site)
		memoKey := site.ID + strconv.FormatBool(rootParams)
		findings, known := findingsByID[memoKey]
		if !known {
			findings = typefunctions.StaticDataFindings(sess.cache.NodeByID(site.ID), rtOpts, rootParams)
			findingsByID[memoKey] = findings
		}
		if len(findings) == 0 {
			continue
		}
		where := diagnostics.Site{FilePath: site.File}
		if site.Call != nil {
			where = sess.staticCallSite(site)
		}
		for _, finding := range findings {
			diags = append(diags, diagnostics.New(finding.Code, where, finding.Args...))
		}
	}
	return diags
}

// reportStaticRefusals stops a static build on what has no static form there: a refused pure function a type
// function module reaches, and each demanded entry that was dropped, which other modes stub with an identity.
func (sess *Session) reportStaticRefusals(graph entrymodules.Graph, sites []protocol.Site, rtOpts typefunctions.RenderOpts) {
	diagSink := rtOpts.DiagSink
	if diagSink == nil {
		return
	}
	*diagSink = append(*diagSink, sess.staticDataDiagnostics(sites, rtOpts)...)
	own, installed := sess.overrideIDs(), sess.installedOverrideIDs()
	for _, entry := range graph.StaticRefusals() {
		switch {
		case own[entry.Key]:
			// An override of this program already reports override-static-unsupported at its call.
		case installed[entry.Key]:
			// An installed package's override has no call here: it is reported once a static module reaches it.
			*diagSink = append(*diagSink, diagnostics.New(diagnostics.CodeOverrideStaticUnsupported, diagnostics.Site{}, "override "+entry.Key))
		default:
			*diagSink = append(*diagSink, diagnostics.New(entry.StaticRefusal.Code, diagnostics.Site{}, entry.StaticRefusal.Args...))
		}
	}
	*diagSink = append(*diagSink, sess.staticSiteDiagnostics(sites)...)
	reported := map[string]bool{}
	for _, site := range sites {
		if site.ID == "" {
			continue
		}
		for _, fnId := range siteFnIds(site) {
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

// mionDataClasses are mion's own classes a route carries as data: they travel by their data members.
var mionDataClasses = map[string]bool{"TypedError": true, "RpcError": true, "FatalError": true, "HeadersSubset": true}

// mionClass reports a class node declared by `@mionjs/core` under one of mion's data class names, so a user
// class with the same name never passes.
func (sess *Session) mionClass(node *reflection.RunType) bool {
	if node == nil || node.ClassRef == nil || !mionDataClasses[node.ClassRef.Name] {
		return false
	}
	tsType := sess.cache.TypeByID(node.ID)
	return tsType != nil && marker.DeclaredInModule(tsType.Symbol(), mionCoreModule, sess.marker.FS)
}
