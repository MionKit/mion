package resolver

import (
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/apimeta"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// staticSitesFileName is the file a static build lists its empty route slots in, under the output root.
const staticSitesFileName = "static-sites.json"

// mionCoreModule declares HeadersSubset, whose constructor takes a headers middleware's functions.
const mionCoreModule = "@mionjs/core"

// staticSiteKind is what a static build does with one marker site.
type staticSiteKind int

const (
	// staticFactory: the whole `createX` call becomes the function's binding.
	staticFactory staticSiteKind = iota
	// staticIdCall: the whole `getRunTypeId` call becomes the id literal.
	staticIdCall
	// staticIdSlot: an InjectRunTypeId slot gets the id literal.
	staticIdSlot
	// staticRouteSlot: a mion route helper slot gets nothing and a static-sites.json row.
	staticRouteSlot
	// staticSkip: the site gets nothing, and another error already stops the build.
	staticSkip
	staticReflection
	staticWrapperSlot
)

// classifyStaticSite reads a site's call; slots counts the sites of the same call.
func classifyStaticSite(site protocol.Site, slots int) staticSiteKind {
	call := site.Call
	if call == nil {
		return staticSkip
	}
	runTypes := call.CalleeModule == marker.DefaultModule
	if site.FnId == "" {
		switch {
		case call.Mock:
			return staticWrapperSlot
		case runTypes && call.Callee == "getRunType":
			return staticReflection
		case runTypes && call.Callee == "getRunTypeId" && slots == 1:
			return staticIdCall
		}
		return staticIdSlot
	}
	if call.CalleeModule == apimeta.RouterModule || call.CalleeModule == mionCoreModule {
		// mion's route helpers and the HeadersSubset a route middleware takes: the static router fills them.
		return staticRouteSlot
	}
	if runTypes && strings.HasPrefix(call.Callee, "override") {
		// overrideX: its own static-override-unsupported stops the build.
		return staticSkip
	}
	if runTypes && siteFamilyTag(site, site.FnId) == "csr" {
		// registerClassSerializer: the csr module's own refusal stops the build.
		return staticSkip
	}
	if runTypes && strings.HasPrefix(call.Callee, "create") && len(site.FnIds) == 0 && slots == 1 {
		return staticFactory
	}
	return staticWrapperSlot
}

// sitesPerCall counts the sites each call holds, by call start and file.
func sitesPerCall(sites []protocol.Site) map[string]int {
	counts := map[string]int{}
	for _, site := range sites {
		if site.Call != nil {
			counts[staticCallKey(site)]++
		}
	}
	return counts
}

func staticCallKey(site protocol.Site) string {
	return site.File + "\x00" + strconv.Itoa(site.Call.Start)
}

// staticSiteDiagnostics reports the sites a static build cannot fill.
func (sess *Session) staticSiteDiagnostics(sites []protocol.Site) []diagnostics.Diagnostic {
	counts := sitesPerCall(sites)
	var diags []diagnostics.Diagnostic
	seen := map[string]bool{}
	for _, site := range sites {
		kind := classifyStaticSite(site, counts[staticCallKey(site)])
		if kind != staticReflection && kind != staticWrapperSlot {
			continue
		}
		key := staticCallKey(site)
		if seen[key] {
			continue
		}
		seen[key] = true
		where := sess.staticCallSite(site)
		if kind == staticReflection {
			diags = append(diags, diagnostics.New(diagnostics.CodeStaticMarkerReflection, where))
			continue
		}
		callee := site.Call.Callee
		if callee == "" {
			callee = site.Call.Local
		}
		diags = append(diags, diagnostics.New(diagnostics.CodeStaticMarkerWrapperSlot, where, callee))
	}
	return diags
}

// staticCallSite is the diagnostic span of a site's call.
func (sess *Session) staticCallSite(site protocol.Site) diagnostics.Site {
	sourceFile, err := sess.sourceFile(site.File)
	if err != nil || sourceFile == nil {
		return diagnostics.Site{FilePath: site.File}
	}
	startLine, startCol := textpos.LineCol(sourceFile, site.Call.Start)
	endLine, endCol := textpos.LineCol(sourceFile, site.Call.End)
	return diagnostics.Site{FilePath: site.File, StartLine: startLine, StartCol: startCol, EndLine: endLine, EndCol: endCol}
}

// staticSiteRow is one route slot a static build left empty, for the static router to fill by name.
type staticSiteRow struct {
	File   string `json:"file"`
	Pos    int    `json:"pos"`
	Slot   string `json:"slot"`
	TypeId string `json:"typeId"`
	// Fns maps each function family the slot asks for to its entry key; the import name is `__rt_<key>`.
	Fns map[string]string `json:"fns"`
}

// staticSiteRows lists every route slot of sites, in file and position order.
func (sess *Session) staticSiteRows(sites []protocol.Site) []staticSiteRow {
	counts := sitesPerCall(sites)
	rows := []staticSiteRow{}
	for _, site := range sites {
		if classifyStaticSite(site, counts[staticCallKey(site)]) != staticRouteSlot {
			continue
		}
		fns := map[string]string{}
		for _, fnId := range siteFnIds(site) {
			fns[staticFamilyName(site, fnId)] = fnId + "_" + site.ID
		}
		rows = append(rows, staticSiteRow{File: sess.relativeSiteFile(site.File), Pos: site.Pos, Slot: site.Call.Slot, TypeId: site.ID, Fns: fns})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].File != rows[j].File {
			return rows[i].File < rows[j].File
		}
		if rows[i].Pos != rows[j].Pos {
			return rows[i].Pos < rows[j].Pos
		}
		return rows[i].Slot < rows[j].Slot
	})
	return rows
}

// staticRouteFamilies drops a route slot's JSON families, a static build writes no JSON encode / decode yet;
// false drops a slot that asks for nothing else.
func staticRouteFamilies(site protocol.Site) (protocol.Site, bool) {
	if site.Call == nil || site.FnId == "" || (site.Call.CalleeModule != apimeta.RouterModule && site.Call.CalleeModule != mionCoreModule) {
		return site, true
	}
	var fnIds []string
	for _, fnId := range siteFnIds(site) {
		if !typefunctions.StaticJsonFamily(siteFamilyTag(site, fnId)) {
			fnIds = append(fnIds, fnId)
		}
	}
	if len(fnIds) == len(siteFnIds(site)) {
		return site, true
	}
	if len(fnIds) == 0 {
		return site, false
	}
	var demand []protocol.SiteDemand
	for _, fnDemand := range site.Demand {
		if !typefunctions.StaticJsonFamily(fnDemand.FamilyTag) {
			demand = append(demand, fnDemand)
		}
	}
	site.Demand, site.FnId, site.FnIds = demand, fnIds[0], nil
	if len(fnIds) > 1 {
		site.FnIds = fnIds
	}
	return site, true
}

// routeHelperSite is any slot of a mion route helper: a route's own fast path.
func routeHelperSite(site protocol.Site) bool {
	return site.Call != nil && site.Call.CalleeModule == apimeta.RouterModule
}

// mionSlotRouteSite: a route return the router package declares (`@thrownErrors`, `mion@platformError`) is a slot root.
func (sess *Session) mionSlotRouteSite(site protocol.Site) bool {
	if !routeHelperSite(site) || site.Call.Slot != "returnFns" {
		return false
	}
	owner, _ := marker.PackageOfFile(sess.absPath(site.File), sess.Program.FS)
	return owner == apimeta.RouterModule
}

// rootParamsSite is the params slot of a mion route helper, a tuple the build makes from the handler signature.
func rootParamsSite(site protocol.Site) bool {
	return site.Call != nil && site.Call.CalleeModule == apimeta.RouterModule && site.Call.Slot == "paramsFns"
}

// rootParamsIdSite is the params id slot of a mion route helper: in a static build it names the same params twin.
func rootParamsIdSite(site protocol.Site) bool {
	return site.Call != nil && site.Call.CalleeModule == apimeta.RouterModule && site.Call.Slot == "paramsId"
}

// paramsRoots are the route params ids of sites; a static build takes them as `TP_<id>`, an object keyed by position.
func (sess *Session) paramsRoots(sites []protocol.Site) map[string]bool {
	ids := map[string]bool{}
	for _, site := range sites {
		if rootParamsSite(site) {
			ids[site.ID] = true
		}
	}
	return ids
}

// siteFnIds is the fnId list of a site: the multi-function list, else the lone fnId.
func siteFnIds(site protocol.Site) []string {
	if len(site.FnIds) > 0 {
		return site.FnIds
	}
	return []string{site.FnId}
}

// staticFamilyName is the operation name of one fnId of a site, the tag when none is known.
func staticFamilyName(site protocol.Site, fnId string) string {
	tag := siteFamilyTag(site, fnId)
	if composite, ok := constants.JsonCompositeByTag(tag); ok {
		return composite.OpName
	}
	if op, ok := operations.ByFamilyTag(tag); ok {
		return op.Name
	}
	return tag
}

func (sess *Session) relativeSiteFile(file string) string {
	if rel, err := filepath.Rel(sess.workingDir(), sess.absPath(file)); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(file)
}

// staticRewrite turns one file's sites into a static build's rewrites; no site is left for the default injection.
func staticRewrite(sourceFile *ast.SourceFile, file string, sites []protocol.Site) []protocol.Replacement {
	counts := sitesPerCall(sites)
	var replacements []protocol.Replacement
	var replaced []textRange
	replacedLocals := map[string]bool{}
	idSlots := map[int][]protocol.Site{}
	var idSlotOrder []int
	for _, site := range sites {
		switch classifyStaticSite(site, counts[staticCallKey(site)]) {
		case staticFactory:
			binding := entrymodules.BindingName(entrymodules.ModuleName(site.FnId+"_"+site.ID, entrymodules.KindTypeFn))
			replacements = append(replacements, protocol.Replacement{
				File:       file,
				Start:      site.Call.Start,
				End:        site.Call.End,
				Text:       binding,
				ImportFrom: entrymodules.ImportSpecifier(entrymodules.ModuleName(site.FnId+"_"+site.ID, entrymodules.KindTypeFn)),
			})
			replaced = append(replaced, textRange{site.Call.Start, site.Call.End})
			if site.Call.Local != "" {
				replacedLocals[site.Call.Local] = true
			}
		case staticIdCall:
			replacements = append(replacements, protocol.Replacement{File: file, Start: site.Call.Start, End: site.Call.End, Text: jsquote.Single(site.ID)})
			replaced = append(replaced, textRange{site.Call.Start, site.Call.End})
			if site.Call.Local != "" {
				replacedLocals[site.Call.Local] = true
			}
		case staticIdSlot:
			if _, ok := idSlots[site.Pos]; !ok {
				idSlotOrder = append(idSlotOrder, site.Pos)
			}
			idSlots[site.Pos] = append(idSlots[site.Pos], site)
		}
	}
	for _, pos := range idSlotOrder {
		replacements = append(replacements, idSlotInsertion(file, idSlots[pos]))
	}
	return append(replacements, unusedImportRemovals(sourceFile, file, replacedLocals, replaced)...)
}

type textRange struct{ start, end int }

// idSlotInsertion writes each InjectRunTypeId slot's id literal before the call's closing paren, `undefined` in gaps.
func idSlotInsertion(file string, slots []protocol.Site) protocol.Replacement {
	sort.Slice(slots, func(i, j int) bool { return slots[i].ParamIndex < slots[j].ParamIndex })
	first := slots[0]
	byIndex := map[int]string{}
	maxIndex := first.ArgsCount
	for _, slot := range slots {
		byIndex[slot.ParamIndex] = jsquote.Single(slot.ID)
		maxIndex = max(maxIndex, slot.ParamIndex)
	}
	parts := make([]string, 0, maxIndex-first.ArgsCount+1)
	for index := first.ArgsCount; index <= maxIndex; index++ {
		if literal, ok := byIndex[index]; ok {
			parts = append(parts, literal)
		} else {
			parts = append(parts, "undefined")
		}
	}
	text := strings.Join(parts, ", ")
	if first.NoArgList {
		text = "(" + text + ")"
	} else if first.ArgsCount > 0 && !first.TrailingComma {
		text = ", " + text
	}
	return protocol.Replacement{File: file, Start: first.Pos, End: first.Pos, Text: text}
}

// unusedImportRemovals drops named imports read only inside the replaced calls, and a declaration left with no names.
func unusedImportRemovals(sourceFile *ast.SourceFile, file string, locals map[string]bool, replaced []textRange) []protocol.Replacement {
	if len(locals) == 0 {
		return nil
	}
	text := sourceFile.Text()
	used := map[string]bool{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindImportDeclaration {
			return false
		}
		if node.Kind == ast.KindIdentifier && locals[node.Text()] && !insideRanges(node.End(), replaced) {
			used[node.Text()] = true
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	var out []protocol.Replacement
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		clause := statement.AsImportDeclaration().ImportClause
		if clause == nil || clause.AsImportClause().NamedBindings == nil || clause.AsImportClause().NamedBindings.Kind != ast.KindNamedImports {
			continue
		}
		elements := clause.AsImportClause().NamedBindings.AsNamedImports().Elements.Nodes
		var drop []*ast.Node
		for _, element := range elements {
			name := element.Name().Text()
			if locals[name] && !used[name] && !element.AsImportSpecifier().IsTypeOnly {
				drop = append(drop, element)
			}
		}
		if len(drop) == 0 {
			continue
		}
		if len(drop) == len(elements) && clause.Name() == nil {
			start := scanner.GetTokenPosOfNode(statement, sourceFile, false)
			end := statement.End()
			if end < len(text) && text[end] == '\n' {
				end++
			}
			out = append(out, protocol.Replacement{File: file, Start: start, End: end, Text: ""})
			continue
		}
		named := clause.AsImportClause().NamedBindings
		kept := make([]string, 0, len(elements)-len(drop))
		for _, element := range elements {
			if !slices.Contains(drop, element) {
				kept = append(kept, text[scanner.GetTokenPosOfNode(element, sourceFile, false):element.End()])
			}
		}
		out = append(out, protocol.Replacement{File: file, Start: scanner.GetTokenPosOfNode(named, sourceFile, false), End: named.End(), Text: "{" + strings.Join(kept, ", ") + "}"})
	}
	return out
}

func insideRanges(pos int, ranges []textRange) bool {
	for _, r := range ranges {
		if pos > r.start && pos <= r.end {
			return true
		}
	}
	return false
}
