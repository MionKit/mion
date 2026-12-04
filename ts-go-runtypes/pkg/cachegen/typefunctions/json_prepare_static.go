package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emitStaticPrepare is prepareForJsonClone in emitMode static: it builds the wire value as typed literals (R4).
// A composite block guards its own data shape, so a context function reading the accessor again stays narrowed.
func emitStaticPrepare(rt *reflection.RunType, ctx *EmitContext) RTCode {
	a := ctx.Vλl
	switch rt.Kind {
	case reflection.KindVoid, reflection.KindUndefined:
		if staticWrappedRoot(ctx.walker, rt) {
			// The encoder writes this root as `[null]`, so its prepared value is the `null` inside.
			return RTCode{Code: "null", Type: CodeE}
		}
		return RTCode{Code: "undefined", Type: CodeE}
	case reflection.KindBigInt:
		return RTCode{Code: a + ".toString()", Type: CodeE}
	case reflection.KindLiteral:
		if decimal, ok := staticBigIntLiteral(rt); ok {
			// The wire type is the literal's own text: `.toString()` types as a plain string.
			return RTCode{Code: quoteJS(decimal), Type: CodeE}
		}
		return RTCode{Code: a, Type: CodeE}
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindNull, reflection.KindEnum,
		reflection.KindTemplateLiteral, reflection.KindAny, reflection.KindUnknown, reflection.KindObject, reflection.KindIntersection:
		return RTCode{Code: a, Type: CodeE}
	case reflection.KindClass:
		return emitStaticClassPrepare(rt, ctx, a)
	case reflection.KindObjectLiteral:
		return emitStaticObjectPrepare(rt, ctx, a)
	case reflection.KindArray:
		return emitStaticArrayPrepare(rt, ctx, a)
	case reflection.KindTuple:
		return emitStaticTuplePrepare(rt, ctx, a)
	case reflection.KindUnion:
		return emitStaticUnionPrepare(rt, ctx, a)
	}
	return RTCode{Code: "", Type: CodeNS}
}

// staticBigIntLiteral is a bigint literal's decimal text, false for any other literal.
func staticBigIntLiteral(rt *reflection.RunType) (string, bool) {
	if literalFlavour(rt) != litBigInt {
		return "", false
	}
	decimal, ok := rt.Literal.(string)
	return decimal, ok && IsDecimalInteger(decimal)
}

func emitStaticClassPrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if _, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return RTCode{Code: a + ".toJSON()", Type: CodeE}
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		return RTCode{Code: a + ".toISOString()", Type: CodeE}
	case reflection.SubKindUrl:
		return RTCode{Code: a + ".href", Type: CodeE}
	case reflection.SubKindMap, reflection.SubKindSet:
		return emitStaticIterablePrepare(rt, ctx, a)
	case reflection.SubKindNone:
		if ctx.StaticMionClass(rt) {
			return emitStaticMionClassPrepare(rt, ctx, a)
		}
		ctx.EmitDiagnostic(diagnostics.CodeStaticDataClassInstance, staticPath(a), rt.TypeName)
	}
	return RTCode{Code: "", Type: CodeNS}
}

// staticWireLocal declares the typed local a composite builds its wire into.
func staticWireLocal(rt *reflection.RunType, ctx *EmitContext, prefix, init string) (string, string, bool) {
	wire, ok := ctx.StaticWireText(rt, WireExact)
	if !ok {
		return "", "", false
	}
	if rt.Readonly {
		// Every wire a body fills item by item is an array: its mutable twin returns as the readonly wire.
		wire = "(" + wire + ")[number][]"
	}
	name := ctx.NextLocalVar(prefix)
	return name, "const " + name + ": " + wire + " = " + init + ";", true
}

// staticFilledLocal types a local filled item by item as a readonly collection's mutable twin, returned as readonly.
func staticFilledLocal(rt *reflection.RunType, text string) string {
	if !rt.Readonly {
		return text
	}
	switch rt.SubKind {
	case reflection.SubKindMap:
		if rest, ok := strings.CutPrefix(text, "ReadonlyMap<"); ok {
			return "Map<" + rest
		}
		return "(" + text + " extends ReadonlyMap<infer K, infer V> ? Map<K, V> : never)"
	case reflection.SubKindSet:
		if rest, ok := strings.CutPrefix(text, "ReadonlySet<"); ok {
			return "Set<" + rest
		}
		return "(" + text + " extends ReadonlySet<infer I> ? Set<I> : never)"
	}
	return "(" + text + ")[number][]"
}

func emitStaticObjectPrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}
	guard := "typeof " + a + " === 'object' && " + a + " !== null" + takeStaticNarrow(a, ctx)
	var required, optional []string
	var rVar string
	pending := func(name string, safe bool, value string) string {
		return propertyAccessor("%R", name, safe) + " = " + value + ";"
	}
	for _, slot := range collectCompactDeclaredSlots(rt, ctx) {
		if holdsOnlyUndefined(slot.childRef, ctx) {
			// JSON leaves out a key holding `undefined`, so the wire never has it.
			continue
		}
		accessor := propertyAccessor(a, slot.name, slot.isSafeName)
		value, ok := staticChild(slot.childRef, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		key := slot.name
		if !slot.isSafeName {
			key = quoteJS(slot.name)
		}
		if !slot.optional {
			required = append(required, key+": "+value)
			continue
		}
		optional = append(optional, "if ("+namedPropertyPresenceTest(slot.name, a, accessor)+") "+pending(slot.name, slot.isSafeName, value))
	}
	rVar, decl, ok := staticWireLocal(rt, ctx, "w", "{"+strings.Join(required, ", ")+"}")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	var body strings.Builder
	body.WriteString("if (" + guard + ") {" + decl)
	for _, line := range optional {
		body.WriteString(strings.ReplaceAll(line, "%R", rVar))
	}
	sweep, ok := staticIndexSweep(rt, ctx, a, rVar, unsafeKeySkip, true)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	body.WriteString(sweep)
	body.WriteString("return " + rVar + ";} return " + a + " as never")
	return RTCode{Code: body.String(), Type: CodeRB}
}

// staticIndexSweep is the `for in` over an object's index signatures, writing each key once into rVar. A signature
// repeating an earlier one's value type is left out (`Record<string | number, T>` splits in two); a key pattern
// claims its keys first, the last plain signature takes the rest, as in the other builds. skipUndefined leaves a key
// holding only `undefined` out, as JSON does. False when a value has no static form.
func staticIndexSweep(rt *reflection.RunType, ctx *EmitContext, a, rVar string, keyGuard func(string) string, skipUndefined bool) (string, bool) {
	var signatures []*reflection.RunType
	seen := map[string]bool{}
	for _, signature := range liveIndexSignatures(rt, ctx) {
		if valueID := indexSigValueID(signature, ctx); valueID != "" {
			if seen[valueID] {
				continue
			}
			seen[valueID] = true
		}
		signatures = append(signatures, signature)
	}
	if len(signatures) == 0 {
		return "", true
	}
	keyVar := ctx.NextLocalVar("k")
	ctx.SetLocalType(keyVar, "string")
	var arms strings.Builder
	plain := ""
	for _, signature := range signatures {
		write := "continue;"
		if !skipUndefined || !holdsOnlyUndefined(signature.Child, ctx) {
			value, ok := staticChild(signature.Child, a+"["+keyVar+"]!", ctx)
			if !ok {
				return "", false
			}
			write = rVar + "[" + keyVar + "] = " + value + ";"
		}
		keyRegexVar := ""
		if len(signatures) > 1 {
			keyRegexVar = indexSignatureKeyRegexVar(signature, ctx)
		}
		if keyRegexVar == "" {
			plain = write
			continue
		}
		arms.WriteString("if (" + keyRegexVar + ".test(" + keyVar + ")) {" + strings.TrimSuffix(write, "continue;") + "continue;}")
	}
	if len(signatures) == 1 && plain == "continue;" {
		return "", true
	}
	return "for (const " + keyVar + " in " + a + ") {" + keyGuard(keyVar) +
		declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), keyVar) + arms.String() + plain + "}", true
}

// holdsOnlyUndefined is a member or index signature value JSON leaves out with its key.
func holdsOnlyUndefined(ref *reflection.RunType, ctx *EmitContext) bool {
	child := ctx.ResolveRef(ref)
	return child != nil && (child.Kind == reflection.KindUndefined || child.Kind == reflection.KindVoid)
}

func emitStaticArrayPrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: a, Type: CodeE}
	}
	indexVar := ctx.NextLocalVar("i")
	item, ok := staticSlot(rt.Child, a+"["+indexVar+"]!", ctx)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if item == a+"["+indexVar+"]!" {
		return RTCode{Code: a, Type: CodeE}
	}
	out, decl, ok := staticWireLocal(rt, ctx, "p", "[]")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	return RTCode{Code: "if (Array.isArray(" + a + ")) {" + decl + " for (let " + indexVar + " = 0; " + indexVar + " < " + a + ".length; " +
		indexVar + "++) {" + out + ".push(" + item + ")} return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// staticWrappedRoot reports a prepare root with no top level JSON form, which the encoder wraps as `[<prepared>]`.
func staticWrappedRoot(walker *Walker, rt *reflection.RunType) bool {
	return walker.RootType != nil && rt.ID == walker.RootType.ID && rootNeedsDataOnlyWrap(rt) && walker.FamilyTag == "pjs"
}

// staticSlot is an array item's or tuple slot's wire value: an `undefined` one is `null`, as JSON writes it there.
func staticSlot(ref *reflection.RunType, a string, ctx *EmitContext) (string, bool) {
	if resolved := ctx.ResolveRef(ref); resolved != nil && staticWireClass(resolved) == "undefined" {
		return "null", true
	}
	return staticChild(ref, a, ctx)
}

func emitStaticTuplePrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if isStaticParamsRoot(ctx, a) {
		return emitStaticParamsPrepare(rt, ctx, a)
	}
	var slots []string
	for index, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil {
			continue
		}
		if member.Optional || member.Kind == reflection.KindRest {
			ctx.EmitDiagnostic(diagnostics.CodeStaticDataTupleLayout, staticPath(a))
			return RTCode{Code: "", Type: CodeNS}
		}
		value, ok := staticSlot(member.Child, a+"["+strconv.Itoa(index)+"]", ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		slots = append(slots, value)
	}
	out, decl, ok := staticWireLocal(rt, ctx, "t", "["+strings.Join(slots, ", ")+"]")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	return RTCode{Code: "if (Array.isArray(" + a + ")) {" + decl + " return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// emitStaticParamsPrepare writes route params from `TP_<id>` as their object wire: an absent optional stays absent.
func emitStaticParamsPrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	var before, required, after []string
	for index, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil || member.Child == nil || ctx.ResolveRef(member.Child) == nil {
			continue
		}
		key := quoteJS(strconv.Itoa(index))
		slot := a + "[" + key + "]"
		if isRestTupleMember(member) {
			iVar := ctx.NextLocalVar("i")
			value, ok := staticSlot(member.Child, slot+"["+iVar+"]!", ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			item, ok := ctx.StaticWireText(ctx.ResolveRef(member.Child), WireExact)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			// Filled before the literal: the wire's rest key is optional, so the literal's own array is not known to be there.
			list := ctx.NextLocalVar("l")
			before = append(before, "const "+list+": ("+item+")[] = []; for (let "+iVar+" = 0; "+iVar+" < "+slot+".length; "+iVar+"++) {"+list+".push("+value+");}")
			required = append(required, key+": "+list)
			continue
		}
		if member.Optional {
			local := ctx.NextLocalVar("o")
			value, ok := staticChild(member.Child, local, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			after = append(after, "const "+local+" = "+slot+"; if ("+local+" !== undefined) {%R["+key+"] = "+value+";}")
			continue
		}
		value, ok := staticSlot(member.Child, slot, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		required = append(required, key+": "+value)
	}
	out, decl, ok := staticWireLocal(rt, ctx, "t", "{"+strings.Join(required, ", ")+"}")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	return RTCode{Code: "if (typeof " + a + " === 'object' && " + a + " !== null) {" + strings.Join(before, "") + decl + strings.ReplaceAll(strings.Join(after, ""), "%R", out) +
		" return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// emitStaticIterablePrepare writes a Map as its `{k, v}` entry array and a Set as its item array.
func emitStaticIterablePrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	entryVar := ctx.NextLocalVar("e")
	inners := iterableInnerTypes(rt, ctx)
	var values []string
	var texts []string
	for index, inner := range inners {
		if inner == nil {
			return RTCode{Code: "", Type: CodeNS}
		}
		texts = append(texts, ctx.StaticTypeText(inner))
		accessor := entryVar
		if isMap {
			accessor += "[" + strconv.Itoa(index) + "]"
		}
		value, ok := staticSlot(inner, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		values = append(values, value)
	}
	if isMap {
		ctx.SetLocalType(entryVar, "["+strings.Join(texts, ", ")+"]")
	} else if len(texts) == 1 {
		ctx.SetLocalType(entryVar, texts[0])
	}
	identity := !isMap
	for index, value := range values {
		accessor := entryVar
		if isMap {
			accessor += "[" + strconv.Itoa(index) + "]"
		}
		identity = identity && value == accessor
	}
	if identity {
		return RTCode{Code: "Array.from(" + a + ")", Type: CodeE}
	}
	item := values[0]
	if isMap {
		item = "{k: " + values[0] + ", v: " + values[1] + "}"
	}
	out, decl, ok := staticWireLocal(rt, ctx, "p", "[]")
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	ctor := "Set"
	if isMap {
		ctor = "Map"
	}
	loopVar := entryVar
	if !readsName(item, entryVar) {
		loopVar = "_" + entryVar
	}
	return RTCode{Code: "if (" + a + " instanceof " + ctor + ") {" + decl + " for (const " + loopVar + " of " + a + ") {" + out + ".push(" + item + ")} return " +
		out + ";} return " + a + " as never", Type: CodeRB}
}

// staticDataTest narrows a union member on x by JSON or built in class; an object member excludes the union's instances.
func staticDataTest(resolved *reflection.RunType, x string, instanceClasses []string) string {
	if resolved.Kind == reflection.KindClass {
		if info, ok := reflection.TemporalInfoBySubKind(resolved.SubKind); ok {
			return x + " instanceof " + info.Builtin
		}
		switch resolved.SubKind {
		case reflection.SubKindDate:
			return x + " instanceof Date"
		case reflection.SubKindUrl:
			return x + " instanceof URL"
		case reflection.SubKindMap:
			return x + " instanceof Map"
		case reflection.SubKindSet:
			return x + " instanceof Set"
		}
		return ""
	}
	switch staticWireClass(resolved) {
	case "string":
		if decimal, ok := staticBigIntLiteral(resolved); ok {
			// `1n | 2n` share a typeof: the literal tells them apart.
			return x + " === " + decimal + "n"
		}
		if resolved.Kind == reflection.KindBigInt || resolved.Kind == reflection.KindLiteral {
			return "typeof " + x + " === 'bigint'"
		}
		return "typeof " + x + " === 'string'"
	case "number", "boolean":
		return "typeof " + x + " === '" + staticWireClass(resolved) + "'"
	case "null":
		return x + " === null"
	case "undefined":
		return x + " === undefined"
	case "array":
		return "Array.isArray(" + x + ")"
	case "object":
		test := unknownKeysObjectGuard(x)
		for _, class := range instanceClasses {
			test += " && !(" + x + " instanceof " + class + ")"
		}
		return test
	case "literal":
		if literal, ok := plainLiteralJS(resolved); ok {
			return x + " === " + literal
		}
	}
	return ""
}

// staticInstanceClasses lists the built in classes a union's members are instances of.
func staticInstanceClasses(members []*reflection.RunType) []string {
	var classes []string
	for _, member := range members {
		if member.Kind != reflection.KindClass {
			continue
		}
		test := staticDataTest(member, "", nil)
		if class, ok := strings.CutPrefix(test, " instanceof "); ok {
			classes = append(classes, class)
		}
	}
	return classes
}

// staticMergedKeysPlain reports a merged object arm (index -1) payload that holds exactly each object member's keys, its own wire.
func staticMergedKeysPlain(layout FlatLayout) bool {
	if len(layout.ObjectMembers) < 2 {
		return true
	}
	for _, prop := range layout.MergedProps {
		if prop.HasStrippedCandidate || (prop.NeedsSubWrap && len(prop.Candidates) > 1) {
			return false
		}
	}
	return true
}

// staticEnvelope is a static build's union envelope: a string index, the one discriminant scriptc's fast parser takes.
func staticEnvelope(index, value string) string {
	return "{i: " + quoteJS(index) + ", v: " + value + "}"
}

// emitStaticUnionPrepare encodes each member after its own narrowing test, never merged into one record (R3, R4).
// An enveloped member's local is typed with the union's wire, so the envelope keeps its literal index.
func emitStaticUnionPrepare(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	layout := buildFlatLayout(rt, ctx)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: a, Type: CodeE}
	}
	if layout.atomicOnlyJsonIdentity() {
		return RTCode{Code: a, Type: CodeE}
	}
	// Mion class arms are `instanceof`-tested first, so an error is never taken for data; TypeScript then narrows it away.
	var classTests, classValues []string
	objects := layout.ObjectMembers[:0:0]
	for _, member := range layout.ObjectMembers {
		if !ctx.StaticMionClass(member.Resolved) {
			objects = append(objects, member)
			continue
		}
		value, ok := staticChild(member.Ref, a, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		classTests = append(classTests, a+" instanceof "+member.Resolved.ClassRef.Name)
		classValues = append(classValues, value)
	}
	layout.ObjectMembers = objects
	members := make([]*reflection.RunType, 0, len(layout.AtomicMembers)+len(layout.ObjectMembers))
	for _, member := range layout.AtomicMembers {
		members = append(members, member.Resolved)
	}
	for _, member := range layout.ObjectMembers {
		members = append(members, member.Resolved)
	}
	tested := members[:len(layout.AtomicMembers)+min(1, len(layout.ObjectMembers))]
	// An enveloped member is told apart by its index; a bare one by its JSON class alone.
	if (!layout.AtomicNeedsTuple && !staticArmsDistinct(tested)) || (layout.AtomicNeedsTuple && !staticMergedKeysPlain(layout)) {
		ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
		return RTCode{Code: "", Type: CodeNS}
	}
	classes := staticInstanceClasses(members)
	wire, ok := ctx.StaticWireText(rt, WireExact)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	var clauses []string
	for index, test := range classTests {
		if !layout.AtomicNeedsTuple {
			clauses = append(clauses, "if ("+test+") return "+classValues[index]+";")
			continue
		}
		out := ctx.NextLocalVar("u")
		clauses = append(clauses, "if ("+test+") {const "+out+": "+wire+" = "+staticEnvelope("-1", classValues[index])+"; return "+out+";}")
	}
	clause := func(index string, ref, resolved *reflection.RunType, narrow string) bool {
		test := staticDataTest(resolved, a, classes)
		if test == "" && ctx.StaticMionClass(resolved) {
			test = a + " instanceof " + resolved.ClassRef.Name
		}
		if test == "" {
			return false
		}
		if narrow != "" {
			test += " && " + narrow
		}
		value, ok := staticNarrowedChild(ref, a, narrow, ctx)
		if !ok {
			return false
		}
		if class := staticWireClass(resolved); class == "undefined" || class == "null" {
			// The literal, not the narrowed value: scriptc reads `v` in the tuple as the whole union; JSON writes it `null`.
			value = "null"
		}
		check := unionMemberValidateCheck(resolved, ctx, a)
		if !layout.AtomicNeedsTuple {
			clauses = append(clauses, "if ("+test+" && "+check+") return "+value+";")
			return true
		}
		out := ctx.NextLocalVar("u")
		clauses = append(clauses, "if ("+test+" && "+check+") {const "+out+": "+wire+" = "+staticEnvelope(index, value)+"; return "+out+";}")
		return true
	}
	// Two members with one data test (`Date[] | bigint[]`) only differ by their items: no typed test tells them apart.
	seenTests := map[string]bool{}
	for _, member := range layout.AtomicMembers {
		test := staticDataTest(member.Resolved, a, classes)
		if test != "" && seenTests[test] {
			ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
			return RTCode{Code: "", Type: CodeNS}
		}
		seenTests[test] = true
	}
	for _, member := range layout.AtomicMembers {
		if !clause(strconv.Itoa(member.OriginalIndex), member.Ref, member.Resolved, "") {
			ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	// An object arm is narrowed past every mion class arm, whose test may have failed on its check, not its class.
	notClasses := make([]string, 0, len(classTests))
	for _, test := range classTests {
		notClasses = append(notClasses, "!("+test+")")
	}
	for _, member := range layout.AtomicMembers {
		if ctx.StaticMionClass(member.Resolved) {
			notClasses = append(notClasses, "!("+a+" instanceof "+member.Resolved.ClassRef.Name+")")
		}
	}
	for index, member := range layout.ObjectMembers {
		narrow, ok := staticObjectMemberTest(layout, index, a, ctx)
		if ok && len(notClasses) > 0 {
			narrow = strings.Join(append(append([]string(nil), notClasses...), narrow), " && ")
			narrow = strings.TrimSuffix(narrow, " && ")
		}
		if !ok || !clause("-1", member.Ref, member.Resolved, narrow) {
			ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	return RTCode{Code: strings.Join(clauses, " ") + " throw new Error(" + flatUnionEncodeErrorVar(ctx) + ")", Type: CodeRB}
}
