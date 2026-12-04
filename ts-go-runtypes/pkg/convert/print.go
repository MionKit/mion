package convert

// print.go holds the machinery both target printers share: the walk context (printContext: cycle
// guard, reference resolution, import needs), printDecl, and every helper both targets consume. The
// target cores live in printtype.go and printbuilder.go. Each printer is a pure walk from a
// reflection RunType node to source text with no checker access, so they test in isolation. A shape
// with no native spelling in a target rides the `getRunType<T>()` escape on builders; one with no
// spelling at all reports convert-unsupported-kind and the declaration stays untouched.
//
// Every reflection.RunType field must be printed, refused or excused: the TestPrintersCoverRunType
// tripwire (print_coverage_test.go) fails on a field the printers neither consume nor account for.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// printedDecl is one declaration's replacement text plus the imports it uses.
type printedDecl struct {
	text  string
	needs importNeeds
}

// printContext carries one declaration's printing state, including the import needs the walk
// accumulates.
type printContext struct {
	names   *nameTable
	opts    Options
	decl    *declaration
	resolve func(id string) *reflection.RunType
	needs   importNeeds
	// Set-wide reference state: the run's declaration table, this file's import bindings and
	// in-scope names, the root node's id (self back-edges close on it) and, for the type target
	// only, the declaration's own name.
	set         *Set
	bindings    *fileBindings
	inScope     map[string]bool
	currentFile string
	rootID      string
	selfName    string
	// usedSelf records that a self back-edge printed, so the builders target wraps the whole
	// expression in `RT.circular(…)`.
	usedSelf bool
	// escapeCycle records a refusal fired because embedded type text needed to close a cycle, the
	// one class a type-form declaration recovers from through printLazyPair. Call sites and the type
	// target keep refusing.
	escapeCycle bool
	// innerCycle records a cycle closing BELOW the root, typically an inlined partner that also
	// cycles to itself. `RT.self()` binds the root only, so no value spelling closes that inner
	// knot; like escapeCycle a type-form declaration recovers through the LAZY PAIR, whose real name
	// closes it, while call sites and const-form input keep refusing.
	innerCycle bool
	// walking guards the recursive printers: a node already on the path is a back-edge, closing as a
	// self-reference at the root's id and reporting convert-unsupported-kind anywhere else.
	walking map[string]bool
	// flags turn on the printing a mode needs, as TypeScript's node builder flags do.
	flags printFlags
	// declarations collects the declarations the flagged arms print, as TypeScript's symbol tracker would.
	declarations *DeclPrinter
}

// printFlags are the printing modes beyond `mion convert`'s; a DeclPrinter sets every one.
type printFlags uint32

const (
	// flagsDeclareNamedTypes prints classes, enums, platform classes and recursive shapes as declarations.
	flagsDeclareNamedTypes printFlags = 1 << iota
	// flagsDeclareUniqueSymbols prints a symbol key as `[name]` with a declared unique symbol.
	flagsDeclareUniqueSymbols
	// flagsNonEnumerableTag prints @nonEnumerable, and an accessor outside a class, as a JSDoc tag instead of refusing the member.
	flagsNonEnumerableTag
	// flagsSortMembers prints members sorted by name, since merged declarations bind in file order.
	flagsSortMembers
	// flagsReferenceChildren prints every reference-worthy node below the root as a `t:<id>` placeholder.
	flagsReferenceChildren
	// flagsDataOnly prints the DataOnly<T> projection: no methods, symbols, never, non-public members or opaque values.
	flagsDataOnly
	// flagsMutableMembers drops member and index `readonly` so code can build the value; assignability is unchanged.
	flagsMutableMembers
	// flagsOptionalUndefined prints an optional member as `?: X | undefined`: the reflected type cannot tell it from
	// `?: X`, and under exactOptionalPropertyTypes only the wider one takes both.
	flagsOptionalUndefined
	// flagsFormatBase prints a format as its base type: the brand's keys are optional, so the two assign both ways,
	// and scriptc reads a member of a base type natively but one of `string & {brand}` only at runtime.
	flagsFormatBase
	// flagsStringIndexKey prints a template literal index key as `string`: a loop key is a `string`, which cannot index a
	// pattern keyed record. The pattern is still checked, so the two take the same values.
	flagsStringIndexKey
)

// enter marks a node as on-path and returns the unmark func; the second result is false when the
// node was already on the path.
func (ctx *printContext) enter(node *reflection.RunType) (func(), bool) {
	if node == nil || node.ID == "" {
		return func() {}, true
	}
	if ctx.walking == nil {
		ctx.walking = map[string]bool{}
	}
	if ctx.walking[node.ID] {
		ctx.innerCycle = true
		return nil, false
	}
	ctx.walking[node.ID] = true
	return func() { delete(ctx.walking, node.ID) }, true
}

// anonymousCycleDiag reports a cycle passing through neither the printed declaration's root nor a
// referenceable declaration, which no spelling closes: `self()` binds the root only.
func (ctx *printContext) anonymousCycleDiag() *Diagnostic {
	return &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
		Message: "cycle through an unnamed type has no conversion spelling (name the cycling type and convert it too)"}
}

// declRef resolves a node against the run's declaration table: a self back-edge prints the target's
// self spelling, another declaration's node a name reference. The bool reports whether the node WAS
// a reference, so the caller returns the text instead of walking it.
func (ctx *printContext) declRef(node *reflection.RunType, target Target) (string, *Diagnostic, bool) {
	if node == nil || node.ID == "" || ctx.set == nil {
		return "", nil, false
	}
	if node.ID == ctx.rootID {
		if len(ctx.walking) == 0 {
			// The declaration's own root, unless another declaration with the same structural id
			// already names this exact type, which makes the whole declaration an alias of it.
			if entry, exists := ctx.set.Table[node.ID]; exists && entry.TypeName != "" && entry.TypeName != declLabel(ctx.decl) {
				return ctx.refSpelling(entry, target)
			}
			return "", nil, false
		}
		switch target {
		case TargetType:
			if ctx.selfName == "" {
				// A self back-edge inside an embedded type expression would spell the declaration's
				// own alias inside its own const initializer, which is circular in TS.
				ctx.escapeCycle = true
				return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
					Message: "self-referential type inside an embedded type expression is not convertible"}, true
			}
			return ctx.selfName, nil, true
		case TargetBuilders:
			ctx.usedSelf = true
			ctx.needs.useRT = true
			return ctx.names.RT + ".self()", nil, true
		}
		return "", nil, false
	}
	entry, exists := ctx.set.Table[node.ID]
	if !exists || entry.TypeName == "" || !referenceWorthy(node) {
		return "", nil, false
	}
	if ctx.reaches(node.ID, ctx.rootID) {
		// The referenced declaration cycles back here.
		if target != TargetType {
			// A name reference would make the printed const's type self-referential, which TS
			// rejects, so the partner inlines and the cycle closes at the root.
			return "", nil, false
		}
		if ctx.selfName == "" && ctx.opts.Target == TargetBuilders {
			// In embedded type text of a BUILDERS conversion the referenced name resolves through
			// `InferType<typeof partnerRT>` and the partner's const joins this cycle. Those
			// aliases are EAGER, so TypeScript collapses the knot to `any` and the printed code
			// type-erases the schema; no spelling closes a cycle inside embedded text, so refuse.
			ctx.escapeCycle = true
			return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
				Message: fmt.Sprintf("self-referential type inside an embedded type expression is not convertible (the reference to %s cycles back through this declaration)", entry.TypeName)}, true
		}
		// The pure type target keeps the name: its output leaves every declaration a REAL type and
		// real type references resolve lazily, so the cycle stays legal TS.
	}
	return ctx.refSpelling(entry, target)
}

// refSpelling renders a table reference in the requested target, resolving
// the cross-file spelling and recording import needs.
func (ctx *printContext) refSpelling(entry RefTarget, target Target) (string, *Diagnostic, bool) {
	// A name this file cannot SPELL is not a conversion failure: inlining the structure says the
	// same thing and the id cannot move. Two ways it is unspellable, and neither refuses: the
	// declaring file does not export it, or this file has no import reaching it, the common case for
	// a type the graph reached STRUCTURALLY rather than through anything this file wrote.
	if entry.File != ctx.currentFile && !entry.Exported {
		return "", nil, false
	}
	spelling := entry.TypeName
	if ctx.bindings != nil {
		resolved, keepLocal, needsImport, ok := ctx.bindings.spellForTarget(entry, ctx.currentFile)
		if !ok {
			return "", nil, false
		}
		spelling = resolved
		if keepLocal != "" {
			ctx.needs.keepLocal(keepLocal)
		}
		if needsImport {
			ctx.needs.addForeign(foreignNeed{moduleSpec: ctx.bindings.moduleFor(entry.File), typeName: entry.TypeName, typeOnly: true})
		}
	}
	switch target {
	case TargetType:
		return spelling, nil, true
	case TargetBuilders:
		ctx.needs.useGetRunType = true
		return fmt.Sprintf("%s<%s>()", ctx.names.GetRunType, spelling), nil, true
	}
	return "", nil, false
}

// referenceWorthy gates name references to the kinds users author as named declarations. Atoms,
// literals and format brands always inline, or an aliased `string` would upgrade every
// structurally-equal string in the set to a name reference.
func referenceWorthy(node *reflection.RunType) bool {
	switch node.Kind {
	case reflection.KindObjectLiteral, reflection.KindTuple, reflection.KindUnion,
		reflection.KindArray, reflection.KindFunction, reflection.KindTemplateLiteral,
		reflection.KindEnum, reflection.KindClass, reflection.KindPromise:
		return true
	}
	return false
}

// reaches reports whether targetID is reachable from fromID, the cycle test behind
// reference-vs-inline decisions.
func (ctx *printContext) reaches(fromID, targetID string) bool {
	if fromID == targetID {
		return true
	}
	visited := map[string]bool{}
	queue := []string{fromID}
	found := false
	var scan func(entry *reflection.RunType)
	scan = func(entry *reflection.RunType) {
		if entry == nil || found {
			return
		}
		if entry.ID == targetID {
			found = true
			return
		}
		if entry.Kind == reflection.KindRef {
			if !visited[entry.ID] {
				queue = append(queue, entry.ID)
			}
			return
		}
		// An inline, non-interned node: walk its slots directly.
		entry.EachRefSlot(scan)
	}
	for len(queue) > 0 && !found {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		if id == targetID {
			return true
		}
		node := ctx.resolve(id)
		if node == nil {
			continue
		}
		node.EachRefSlot(scan)
	}
	return found
}

// deref follows a `{kind:-1, id}` ref sentinel to its canonical node.
func (ctx *printContext) deref(node *reflection.RunType) *reflection.RunType {
	if node != nil && node.Kind == reflection.KindRef && ctx.resolve != nil {
		return ctx.resolve(node.ID)
	}
	return node
}

// printDecl renders the replacement statements for one resolved declaration in the target form.
func printDecl(resolved *resolvedDecl, opts Options, names *nameTable, fileCtx *fileContext) (*printedDecl, *Diagnostic) {
	decl := resolved.Decl
	ctx := &printContext{names: names, opts: opts, decl: decl, resolve: resolved.Resolve,
		set: fileCtx.set, bindings: fileCtx.bindings, inScope: fileCtx.inScope,
		currentFile: fileCtx.path, rootID: resolved.Node.ID}
	exportPrefix := ""
	if decl.Exported {
		exportPrefix = "export "
	}
	switch opts.Target {
	case TargetType:
		typeName := decl.Name
		if typeName == "" {
			typeName = names.deriveTypeName(decl.ConstName)
		}
		if typeName == "" {
			return nil, &Diagnostic{Code: CodeNameCollision, Severity: SeverityError, Decl: declLabel(decl),
				Message: fmt.Sprintf("no free type name derivable from %q", decl.ConstName)}
		}
		// The printed TYPE declaration follows the ALIAS's export modifier, since an unexported
		// const may pair with an exported alias other files import; an alias-less const keeps its
		// own.
		typeExportPrefix := exportPrefix
		if decl.Form != TargetType && decl.AliasStmt != nil {
			typeExportPrefix = ""
			if decl.AliasExported {
				typeExportPrefix = "export "
			}
		}
		ctx.selfName = typeName
		typeExpr, diag := ctx.typeExpr(resolved.Node)
		if diag != nil {
			return nil, diag
		}
		return &printedDecl{text: fmt.Sprintf("%stype %s = %s;", typeExportPrefix, typeName, typeExpr), needs: ctx.needs}, nil

	case TargetBuilders:
		builderExpr, diag := ctx.builderExpr(resolved.Node)
		if diag != nil {
			if (ctx.escapeCycle || ctx.innerCycle) && decl.Form == TargetType && decl.Name != "" {
				// Embedded type text needed to close a cycle, or an inlined partner cycles to ITSELF,
				// and no value spelling exists: `RT.self()` cannot appear inside type text and an
				// `InferType<typeof constRT>` chain is EAGER. The LAZY PAIR keeps the declaration
				// a REAL type, whose name resolves lazily, plus a `getRunType<Name>()` handle.
				return printLazyPair(resolved, opts, names, fileCtx)
			}
			return nil, diag
		}
		if ctx.usedSelf {
			// RT.circular ties the knot through Recursive<Body>, whose Self substitution
			// instantiates a TUPLE's slots eagerly, so a cycle closing on a tuple slot has no
			// `RT.circular` spelling. A NAMED type-form declaration recovers through the LAZY
			// PAIR, which sidesteps the substitution; only call sites still refuse on the shape.
			if diag := ctx.eagerTupleCycleDiag(resolved.Node, decl, "RT.circular"); diag != nil {
				if decl.Form == TargetType && decl.Name != "" {
					return printLazyPair(resolved, opts, names, fileCtx)
				}
				return nil, diag
			}
			ctx.needs.useRT = true
			builderExpr = fmt.Sprintf("%s.circular(%s)", ctx.names.RT, builderExpr)
		}
		return assembleConstDecl(decl, names, exportPrefix, builderExpr, ctx.needs)
	}
	return nil, &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(decl), Message: "unknown target"}
}

// printLazyPair renders the lazy-pair builders spelling for a type-form declaration whose cycle only
// closes through embedded type text: a canonical type alias, whose recursion closes on its own REAL
// name, plus a `const <name>RT = getRunType<Name>();` handle. recognizeFile pairs the two statements
// back into one builders-form declaration, so re-running builders is a byte no-op and the type
// target collapses the pair.
func printLazyPair(resolved *resolvedDecl, opts Options, names *nameTable, fileCtx *fileContext) (*printedDecl, *Diagnostic) {
	decl := resolved.Decl
	ctx := &printContext{names: names, opts: opts, decl: decl, resolve: resolved.Resolve,
		set: fileCtx.set, bindings: fileCtx.bindings, inScope: fileCtx.inScope,
		currentFile: fileCtx.path, rootID: resolved.Node.ID, selfName: decl.Name}
	typeExpr, diag := ctx.typeExpr(resolved.Node)
	if diag != nil {
		return nil, diag
	}
	constName := names.deriveConstName(decl.Name)
	if constName == "" {
		return nil, &Diagnostic{Code: CodeNameCollision, Severity: SeverityError, Decl: declLabel(decl),
			Message: fmt.Sprintf("no free const name derivable from %q", decl.Name)}
	}
	exportPrefix := ""
	if decl.Exported {
		exportPrefix = "export "
	}
	ctx.needs.useGetRunType = true
	text := fmt.Sprintf("%stype %s = %s;\n%sconst %s = %s<%s>();",
		exportPrefix, decl.Name, typeExpr, exportPrefix, constName, names.GetRunType, decl.Name)
	return &printedDecl{text: text, needs: ctx.needs}, nil
}

// assembleConstDecl renders `const nameRT = <expr>;` plus, when the source was type-form and the
// type name must survive, the paired `type Name = InferType<typeof nameRT>;` alias. A const-form
// source keeps its existing const name and alias statement.
func assembleConstDecl(decl *declaration, names *nameTable, exportPrefix, expr string, needs importNeeds) (*printedDecl, *Diagnostic) {
	constName := decl.ConstName
	if constName == "" {
		constName = names.deriveConstName(decl.Name)
	}
	if constName == "" {
		return nil, &Diagnostic{Code: CodeNameCollision, Severity: SeverityError, Decl: declLabel(decl),
			Message: fmt.Sprintf("no free const name derivable from %q", decl.Name)}
	}
	text := fmt.Sprintf("%sconst %s = %s;", exportPrefix, constName, expr)
	if decl.Form == TargetType {
		needs.useInferType = true
		text += fmt.Sprintf("\n%stype %s = %s<typeof %s>;", exportPrefix, decl.Name, names.InferType, constName)
	}
	return &printedDecl{text: text, needs: needs}, nil
}

// exactBrandType renders an annotation's exact TypeFormat constructor, merging no defaults, so it is
// provably the reflected brand.
func (ctx *printContext) exactBrandType(annotation *reflection.FormatAnnotation, family formatFamily) (string, bool) {
	paramsText, ok := printFormatParams(annotation.Params, family.BigintParams)
	if !ok {
		return "", false
	}
	ctx.needs.useTypeFormat = true
	return fmt.Sprintf("%s<%s, %s, %s>", ctx.names.TypeFormat, family.Base, quoteSingle(annotation.Name), paramsText), true
}

// structuralParamsPubliclySpellable reports whether a structural annotation's literal params can be
// reconstructed through the PUBLIC params bags (FormattedCollectionParams for the array / Set / Map
// wrappers, FormattedObjectParams for objects). A payload outside that surface, such as
// `uniqueItems: false` against a bag declaring `uniqueItems?: true`, must ride the exact raw-brand
// spelling: the generic bag either fails to compile or resolves a DIFFERENT id.
func structuralParamsPubliclySpellable(annotation *reflection.FormatAnnotation) bool {
	if annotation == nil {
		return true
	}
	isNumber := func(value any) bool { _, ok := value.(float64); return ok }
	isTrue := func(value any) bool { flag, ok := value.(bool); return ok && flag }
	isStringList := func(value any) bool {
		list, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range list {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	}
	var allowed map[string]func(any) bool
	switch annotation.Name {
	case "formattedArray", "formattedSet", "formattedMap":
		// One collection bag for the three families: an array counts items, a Set members, a Map
		// `[key, value]` pairs, and `uniqueItems` reads the same on all three.
		allowed = map[string]func(any) bool{
			"minItems":    isNumber,
			"maxItems":    isNumber,
			"uniqueItems": isTrue,
		}
	case "formattedObject":
		allowed = map[string]func(any) bool{
			"minProperties":  isNumber,
			"maxProperties":  isNumber,
			"closed":         isStringList,
			"closedPatterns": isStringList,
			"additionalOwn":  isStringList,
		}
	default:
		return true
	}
	for key, value := range annotation.Params {
		check, known := allowed[key]
		if !known || !check(value) {
			return false
		}
	}
	return true
}

// rawStructuralBrandType spells a brand whose params sit outside the public bag surface as the raw
// sentinel intersection, matching the reflected annotation byte for byte so the id cannot move. A
// child-carrying slot beside such a payload has no raw spelling and refuses.
func (ctx *printContext) rawStructuralBrandType(node *reflection.RunType, baseText string) (string, *Diagnostic) {
	if len(node.Contains) > 0 || len(node.PatternProps) > 0 || len(node.PropNames) > 0 {
		return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: "structural params outside the public builder surface beside contains/patternProperties/propertyNames are not convertible"}
	}
	paramsText, ok := printFormatParams(node.FormatAnnotation.Params, false)
	if !ok {
		return "", unsupportedDiag(node, ctx.decl)
	}
	ctx.needs.useTF = true
	return fmt.Sprintf("%s & %s.StructuralBrand<%s, %s>", baseText, ctx.names.TF, quoteSingle(node.FormatAnnotation.Name), paramsText), nil
}

// structuralSubPrinter renders a child node in the current target's dialect, threaded into the
// structural helpers.
type structuralSubPrinter func(node *reflection.RunType) (string, *Diagnostic)

// structuralParts renders a node's structural payload as sorted `key: value` parts.
func (ctx *printContext) structuralParts(node *reflection.RunType, params map[string]any, sub structuralSubPrinter, target Target) ([]string, *Diagnostic) {
	var parts []string
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "closed" || key == "closedPatterns" {
			continue
		}
		valueText, ok := paramValueText(params[key], false)
		if !ok {
			return nil, unsupportedDiag(node, ctx.decl)
		}
		parts = append(parts, fmt.Sprintf("%s: %s", key, valueText))
	}
	if len(node.Contains) > 1 {
		return nil, &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: "stacked contains checks are not convertible yet"}
	}
	if len(node.Contains) == 1 {
		check := node.Contains[0]
		childText, diag := sub(check.Child)
		if diag != nil {
			return nil, diag
		}
		parts = append(parts, fmt.Sprintf("contains: %s", childText))
		if check.Min != 1 {
			parts = append(parts, fmt.Sprintf("minContains: %s", strconv.FormatFloat(check.Min, 'g', -1, 64)))
		}
		if check.Max >= 0 {
			parts = append(parts, fmt.Sprintf("maxContains: %s", strconv.FormatFloat(check.Max, 'g', -1, 64)))
		}
	}
	if len(node.PatternProps) > 0 {
		var patternParts []string
		for _, patternCheck := range node.PatternProps {
			valueText, diag := sub(patternCheck.Value)
			if diag != nil {
				return nil, diag
			}
			patternParts = append(patternParts, fmt.Sprintf("%s: %s", quoteSingle(patternCheck.Source), valueText))
		}
		parts = append(parts, fmt.Sprintf("patternProperties: {%s}", strings.Join(patternParts, ", ")))
	}
	if len(node.PropNames) > 1 {
		return nil, &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: "stacked propertyNames checks are not convertible yet"}
	}
	if len(node.PropNames) == 1 {
		keyText, diag := sub(node.PropNames[0])
		if diag != nil {
			return nil, diag
		}
		parts = append(parts, fmt.Sprintf("propertyNames: %s", keyText))
	}
	if closedDiag := ctx.closedParts(node, params, target, &parts); closedDiag != nil {
		return nil, closedDiag
	}
	return parts, nil
}

// closedParts renders the closedness params; both targets carry the lists verbatim.
func (ctx *printContext) closedParts(node *reflection.RunType, params map[string]any, target Target, parts *[]string) *Diagnostic {
	closedValue, hasClosed := params["closed"]
	closedPatternsValue, hasClosedPatterns := params["closedPatterns"]
	if !hasClosed && !hasClosedPatterns {
		return nil
	}
	if hasClosed {
		closedText, ok := paramValueText(closedValue, false)
		if !ok {
			return unsupportedDiag(node, ctx.decl)
		}
		*parts = append(*parts, fmt.Sprintf("closed: %s", closedText))
	}
	if hasClosedPatterns {
		closedPatternsText, ok := paramValueText(closedPatternsValue, false)
		if !ok {
			return unsupportedDiag(node, ctx.decl)
		}
		*parts = append(*parts, fmt.Sprintf("closedPatterns: %s", closedPatternsText))
	}
	return nil
}

// escapeTypeText renders a node's TYPE spelling for an escape inside a const initializer. It runs on
// a FRESH context, the enclosing printer having already entered the node, keeping the root id but no
// self name: embedding the root's own structure is fine, while the empty selfName turns a nested
// back-edge, which would spell the declaration's alias inside its own initializer, into a refusal.
func (ctx *printContext) escapeTypeText(node *reflection.RunType) (string, *Diagnostic) {
	sub := &printContext{names: ctx.names, opts: ctx.opts, decl: ctx.decl, resolve: ctx.resolve,
		set: ctx.set, bindings: ctx.bindings, inScope: ctx.inScope, currentFile: ctx.currentFile, rootID: ctx.rootID}
	text, diag := sub.typeExpr(node)
	ctx.needs.merge(sub.needs)
	ctx.escapeCycle = ctx.escapeCycle || sub.escapeCycle
	return text, diag
}

// unsupportedFormatDiag reports a format family this phase cannot print.
func unsupportedFormatDiag(name string, decl *declaration) *Diagnostic {
	return &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(decl),
		Message: fmt.Sprintf("format family %q is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", name)}
}

// tupleShape is a tuple node partitioned into the three builder positions, in validated order:
// required slots, then optionals, then one rest tail. `labeled` is true only when EVERY slot is
// labeled, as the TS grammar demands, so a partially labeled shape stays unprintable.
type tupleShape struct {
	required       []*reflection.RunType
	optional       []*reflection.RunType
	rest           *reflection.RunType
	requiredLabels []string
	optionalLabels []string
	restLabel      string
	labeled        bool
}

// tupleMembers partitions a tuple node's members, answering false for a layout the printers cannot
// express, such as interleaved optionals.
func (ctx *printContext) tupleMembers(node *reflection.RunType) (*tupleShape, bool) {
	shape := &tupleShape{}
	memberCount, labelCount := 0, 0
	for _, memberRef := range node.Children {
		member := ctx.deref(memberRef)
		if member == nil {
			return nil, false
		}
		inner := ctx.deref(member.Child)
		if inner == nil {
			return nil, false
		}
		memberCount++
		if member.Name != "" {
			labelCount++
		}
		isRest := false
		for _, flag := range member.Flags {
			if flag == "rest" {
				isRest = true
			}
		}
		switch {
		case isRest:
			if shape.rest != nil {
				return nil, false
			}
			shape.rest = inner
			shape.restLabel = member.Name
		case member.Optional:
			if shape.rest != nil {
				return nil, false
			}
			shape.optional = append(shape.optional, inner)
			shape.optionalLabels = append(shape.optionalLabels, member.Name)
		default:
			if len(shape.optional) > 0 || shape.rest != nil {
				return nil, false
			}
			shape.required = append(shape.required, inner)
			shape.requiredLabels = append(shape.requiredLabels, member.Name)
		}
	}
	shape.labeled = memberCount > 0 && labelCount == memberCount
	if labelCount > 0 && labelCount != memberCount {
		// Partially labeled has no printable spelling on either target.
		return nil, false
	}
	return shape, true
}

// unionArms visits a union node's arms, and nothing otherwise. Both eager walks below share it: a
// conditional or alias resolution distributes over a union at once, so an arm never hides a
// self-reference.
func (ctx *printContext) unionArms(node *reflection.RunType, visit func(arm *reflection.RunType)) {
	if node.Kind != reflection.KindUnion {
		return
	}
	for _, armRef := range node.Children {
		if arm := ctx.deref(armRef); arm != nil {
			visit(arm)
		}
	}
}

// eagerTupleCycleDiag refuses a declaration whose cycle closes on a tuple slot, naming the
// back-reference the target would have used, and is nil when the shape is convertible.
func (ctx *printContext) eagerTupleCycleDiag(root *reflection.RunType, decl *declaration, backReference string) *Diagnostic {
	if !ctx.selfLandsInEagerTupleSlot(root) {
		return nil
	}
	return &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(decl),
		Message: fmt.Sprintf("a cycle that closes on a tuple slot is not convertible "+
			"(TypeScript instantiates a tuple's slots eagerly, so %s cannot tie the knot there) — "+
			"put the recursion behind an object, array, Map, Set or function slot", backReference)}
}

// selfLandsInEagerTupleSlot reports whether the declaration's own back-edge sits in a TUPLE SLOT
// that `Recursive<Body>` instantiates EAGERLY.
//
// A tuple is the one container the value-first form cannot tie a knot through: every other slot
// defers, so `RT.circular` walks past it and the knot closes, while a homomorphic map over a TUPLE
// computes every slot up front and unrolls until TypeScript gives up (TS2589). Nested tuples chain
// that eagerness and a union arm inherits it, the substitution distributing.
//
// Converting one anyway emits a builder whose inferred type keeps a raw `Self`, so the declaration
// changes identity and will not convert back. The type form carries it fine, `type Pair = [number,
// Pair]` being an ordinary deferred alias.
func (ctx *printContext) selfLandsInEagerTupleSlot(root *reflection.RunType) bool {
	seen := map[string]bool{}
	var walk func(node *reflection.RunType, crossedTuple bool) bool
	walk = func(node *reflection.RunType, crossedTuple bool) bool {
		node = ctx.deref(node)
		if node == nil {
			return false
		}
		if node.ID == ctx.rootID && crossedTuple {
			return true
		}
		// A node first reached WITHOUT a tuple slot must stay walkable once one has been crossed, so
		// the visited key carries the flag.
		key := node.ID
		if crossedTuple {
			key += "!"
		}
		if seen[key] {
			return false
		}
		seen[key] = true
		found := false
		ctx.unionArms(node, func(arm *reflection.RunType) {
			if !found {
				found = walk(arm, crossedTuple)
			}
		})
		if found || node.Kind != reflection.KindTuple {
			return found
		}
		shape, ok := ctx.tupleMembers(node)
		if !ok {
			return false
		}
		slots := append(append([]*reflection.RunType{}, shape.required...), shape.optional...)
		if shape.rest != nil {
			slots = append(slots, shape.rest)
		}
		for _, slot := range slots {
			if walk(slot, true) {
				return true
			}
		}
		return false
	}
	return walk(root, false)
}

// liveSymbolName resolves the source-level name a node's live symbol is spelled with and checks it
// is bound in this file: the reflected name is the DECLARATION name, which an aliased import would
// not bind.
func (ctx *printContext) liveSymbolName(node *reflection.RunType, kindWord string) (string, *Diagnostic) {
	name := node.TypeName
	if name == "" && node.ClassRef != nil {
		name = node.ClassRef.Name
	}
	if name == "" {
		return "", unsupportedDiag(node, ctx.decl)
	}
	if ctx.inScope != nil && !ctx.inScope[name] {
		return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: fmt.Sprintf("%s %q is not in scope here (aliased imports of live symbols are not convertible — import it under its own name)", kindWord, name)}
	}
	return name, nil
}

// enumMemberFlag reports the `enumMember:` marker a single-member enum reference carries; the
// container name is not reflected, so such references refuse.
func enumMemberFlag(node *reflection.RunType) bool {
	for _, flag := range node.Flags {
		if strings.HasPrefix(flag, "enumMember:") {
			return true
		}
	}
	return false
}

// enumSpelling resolves an enum node to its in-scope declaration name.
func (ctx *printContext) enumSpelling(node *reflection.RunType) (string, *Diagnostic) {
	if enumMemberFlag(node) {
		return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: "a single enum-member reference is not convertible yet (the reflected node does not carry the container name)"}
	}
	return ctx.liveSymbolName(node, "enum")
}

// classSpelling resolves a class node to its TYPE spelling. A builtin name is global and skips the
// scope check; a user class must be bound under its declaration name.
func (ctx *printContext) classSpelling(node *reflection.RunType) (string, *Diagnostic) {
	var name string
	if node.ClassRef != nil && node.ClassRef.Builtin != "" {
		name = node.ClassRef.Builtin
	} else {
		liveName, diag := ctx.liveSymbolName(node, "class")
		if diag != nil {
			return "", diag
		}
		name = liveName
	}
	return ctx.typeArgumentsText(name, node)
}

// typeArgumentsText appends a class node's type arguments to its name.
func (ctx *printContext) typeArgumentsText(name string, node *reflection.RunType) (string, *Diagnostic) {
	if len(node.Arguments) == 0 {
		return name, nil
	}
	var argumentTexts []string
	for _, argumentRef := range node.Arguments {
		argument := ctx.deref(argumentRef)
		argumentText, argumentDiag := ctx.typeExpr(argument)
		if argumentDiag != nil {
			return "", argumentDiag
		}
		argumentTexts = append(argumentTexts, argumentText)
	}
	return fmt.Sprintf("%s<%s>", name, strings.Join(argumentTexts, ", ")), nil
}

// nativeArguments derefs the KindParameter wrappers a Map / Set node carries in Arguments, in order.
func (ctx *printContext) nativeArguments(node *reflection.RunType) []*reflection.RunType {
	var out []*reflection.RunType
	for _, argumentRef := range node.Arguments {
		argument := ctx.deref(argumentRef)
		if argument == nil {
			return nil
		}
		child := ctx.deref(argument.Child)
		if child == nil {
			return nil
		}
		out = append(out, child)
	}
	return out
}

// objectMember is one printable member: its key spelling, quoted when not a safe identifier, plus
// the dereferenced value node, or the signature-bearing node for a method / call signature.
type objectMember struct {
	name          string
	key           string
	optional      bool
	readonly      bool
	nonEnumerable bool
	child         *reflection.RunType
	signatureNode *reflection.RunType
	callSignature bool
	// modifiers, accessor, field and typeless are class members' own (TypeScript's addClassModifiers).
	modifiers string
	accessor  bool
	// accessorTag is the JSDoc tag for an accessor `get` / `set` cannot spell.
	accessorTag string
	field       bool
	typeless    bool
}

// indexSignature is one `[key: K]: V` member.
type indexSignature struct {
	key      *reflection.RunType
	value    *reflection.RunType
	readonly bool
}

// objectMembers collects an object shape's members: properties, method and call signatures (which
// the type target prints and builders escapes as a whole object), plus every index signature. A
// shape only the TYPE form can spell is returned rather than refused, the builders target escaping
// it.
func (ctx *printContext) objectMembers(node *reflection.RunType) ([]*objectMember, []indexSignature, *Diagnostic) {
	var members []*objectMember
	var indexes []indexSignature
	inClass := node.Kind == reflection.KindClass
	for _, memberRef := range node.Children {
		member := ctx.deref(memberRef)
		if member == nil {
			return nil, nil, unsupportedDiag(node, ctx.decl)
		}
		if member.IsStatic {
			// Only a declared class has statics, and the id leaves them out.
			continue
		}
		if ctx.flags&flagsDataOnly != 0 && ctx.isNonDataMember(member) {
			continue
		}
		if member.Kind == reflection.KindIndexSignature {
			indexKey := ctx.deref(member.Index)
			indexValue := ctx.deref(member.Child)
			if indexKey == nil || indexValue == nil {
				return nil, nil, unsupportedDiag(node, ctx.decl)
			}
			// A non-string key, several signatures and named members beside an index all SPELL fine
			// as a type; only the value-first form lacks a word for them, and it escapes (see
			// indexShape).
			indexes = append(indexes, indexSignature{key: indexKey, value: indexValue, readonly: member.Readonly})
			continue
		}
		if member.NonEnumerable && ctx.flags&(flagsNonEnumerableTag|flagsDataOnly) == 0 {
			// The @nonEnumerable JSDoc marker folds into the id but has no printed spelling, and
			// dropping it would move the id, so the declaration refuses.
			return nil, nil, &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
				Message: fmt.Sprintf("member %q is marked @nonEnumerable, which has no conversion spelling yet", member.Name)}
		}
		key, keyDiag := ctx.memberKey(member)
		if keyDiag != nil && member.Kind != reflection.KindCallSignature {
			return nil, nil, keyDiag
		}
		accessor := hasFlag(member, reflection.FlagAccessor)
		switch member.Kind {
		case reflection.KindCallSignature:
			members = append(members, &objectMember{signatureNode: member, callSignature: true})
			continue
		case reflection.KindMethodSignature, reflection.KindMethod:
			members = append(members, &objectMember{
				name:          member.Name,
				key:           key,
				optional:      member.Optional,
				readonly:      member.Readonly,
				nonEnumerable: member.NonEnumerable,
				signatureNode: member,
				modifiers:     classModifiers(member),
				field:         hasFlag(member, reflection.FlagField),
			})
			continue
		case reflection.KindPropertySignature, reflection.KindProperty:
			if accessor && !inClass && ctx.flags&(flagsNonEnumerableTag|flagsDataOnly) == 0 {
				// Same reason as @nonEnumerable: a copy of a class accessor folds into the id with no builder spelling.
				return nil, nil, &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
					Message: fmt.Sprintf("member %q is a class getter or setter, which has no conversion spelling yet", member.Name)}
			}
		default:
			return nil, nil, &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
				Message: fmt.Sprintf("object member %q (%s) is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", member.Name, kindLabel(member.Kind))}
		}
		child := ctx.deref(member.Child)
		if child == nil {
			return nil, nil, unsupportedDiag(node, ctx.decl)
		}
		dataOnly := ctx.flags&flagsDataOnly != 0
		// A typeless `private x;` is how a `.d.ts` hides a private member's type; the id reads it as optional `any`.
		typeless := member.Visibility != nil && *member.Visibility == reflection.VisibilityPrivate && child.Kind == reflection.KindAny
		members = append(members, &objectMember{
			name: member.Name,
			key:  key,
			// The wire may omit a guarded member, so its data projection is optional.
			optional:      member.Optional || (dataOnly && member.NonEnumerable),
			readonly:      member.Readonly,
			nonEnumerable: member.NonEnumerable && !dataOnly,
			child:         child,
			modifiers:     classModifiers(member),
			// Only a class spells `get` / `set`: a mapped copy can be optional, which an accessor cannot.
			accessor:    inClass && accessor,
			accessorTag: accessorTag(member, inClass && !typeless, dataOnly),
			typeless:    typeless,
		})
	}
	if ctx.flags&flagsSortMembers != 0 {
		// Merged declarations list their members in the order the compiler bound the files, which varies.
		sort.SliceStable(members, func(i, j int) bool { return members[i].name < members[j].name })
	}
	return members, indexes, nil
}

// classModifiers spells a class member's visibility and abstract modifiers; other members have neither.
func classModifiers(member *reflection.RunType) string {
	modifiers := ""
	if member.Visibility != nil {
		switch *member.Visibility {
		case reflection.VisibilityProtected:
			modifiers = "protected "
		case reflection.VisibilityPrivate:
			modifiers = "private "
		}
	}
	if member.IsAbstract {
		modifiers += "abstract "
	}
	return modifiers
}

func (ctx *printContext) returnText(signature *reflection.RunType) (string, *Diagnostic) {
	if signature.Return == nil {
		return "void", nil
	}
	return ctx.typeExpr(signature.Return)
}

// memberKey spells a member's key: an identifier, a quoted string or, when declaring unique symbols, a symbol.
func (ctx *printContext) memberKey(member *reflection.RunType) (string, *Diagnostic) {
	if reflection.IsSymbolKeyedName(member.Name) {
		if ctx.flags&flagsDeclareUniqueSymbols != 0 {
			if spelled, ok := ctx.declarations.uniqueSymbolKey(member.Name); ok {
				return "[" + spelled + "]", nil
			}
		}
		return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: fmt.Sprintf("symbol-keyed member %q is not convertible yet", member.Name)}
	}
	if member.IsSafeName {
		return member.Name, nil
	}
	return quoteSingle(member.Name), nil
}

// hasSignatureMembers reports whether any member is a method/call signature.
func hasSignatureMembers(members []*objectMember) bool {
	for _, member := range members {
		if member.signatureNode != nil {
			return true
		}
	}
	return false
}

// accessorTag names the tag keeping a member's id: a copy outside a class, a typeless member, a setter of another type.
// spelled: the member prints `get` / `set`.
func accessorTag(member *reflection.RunType, spelled, dataOnly bool) string {
	noSetter := hasFlag(member, reflection.FlagAccessorNoSetter)
	switch {
	case dataOnly || !hasFlag(member, reflection.FlagAccessor):
		return ""
	case spelled && (!noSetter || member.Readonly || member.Optional):
		return ""
	case noSetter:
		return reflection.FlagAccessorNoSetter
	}
	return reflection.FlagAccessor
}

// hasFlag reports whether the node carries the given free-form flag marker.
func hasFlag(node *reflection.RunType, flag string) bool {
	for _, candidate := range node.Flags {
		if candidate == flag {
			return true
		}
	}
	return false
}

// unsupportedDiag reports a kind outside the current printer coverage.
func unsupportedDiag(node *reflection.RunType, decl *declaration) *Diagnostic {
	return &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(decl),
		Message: fmt.Sprintf("%s is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", kindLabel(node.Kind))}
}

// isNonDataMember reports a member DataOnly<T> drops: a method or call signature, a symbol key, a non-public member, or a
// value with no data form.
func (ctx *printContext) isNonDataMember(member *reflection.RunType) bool {
	switch member.Kind {
	case reflection.KindCallSignature, reflection.KindMethodSignature, reflection.KindMethod:
		return true
	}
	if reflection.IsSymbolKeyedName(member.Name) || member.Name == "__proto__" {
		return true
	}
	if member.Visibility != nil && *member.Visibility != reflection.VisibilityPublic {
		return true
	}
	if member.Kind == reflection.KindIndexSignature {
		return false
	}
	return reflection.NonDataOf(ctx.deref(member.Child), ctx.deref) != reflection.Data
}
