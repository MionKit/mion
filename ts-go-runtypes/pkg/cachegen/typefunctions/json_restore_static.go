package typefunctions

import (
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emitStaticRestore BUILDS a new value from the parse form: changing the input would change a member's type in place.
// Each composite guards its own wire shape, as a context function re-reads it; the rest ends `as never` for validate (R6).
func emitStaticRestore(rt *reflection.RunType, ctx *EmitContext) RTCode {
	code := emitStaticRestoreValue(rt, ctx)
	if len(rt.TypeMeta) > 0 && code.Type == CodeE && code.Code != "" {
		// A brand (`string & {__brand: 'x'}`) is only a type: the wire's plain value is cast to it.
		code.Code = "(" + code.Code + " as never)"
	}
	return code
}

func emitStaticRestoreValue(rt *reflection.RunType, ctx *EmitContext) RTCode {
	a := ctx.Vλl
	switch rt.Kind {
	case reflection.KindUndefined, reflection.KindVoid:
		return RTCode{Code: "undefined", Type: CodeE}
	case reflection.KindBigInt:
		return RTCode{Code: staticBigIntRestore(a, ctx), Type: CodeE}
	case reflection.KindLiteral:
		if decimal, ok := staticBigIntLiteral(rt); ok {
			// Its own wire text gives the literal back; `BigInt()` types as a plain bigint. Any other is left for validate.
			return RTCode{Code: "(" + a + " === " + quoteJS(decimal) + " ? " + decimal + "n : " + a + " as never)", Type: CodeE}
		}
		return RTCode{Code: a, Type: CodeE}
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindNull, reflection.KindEnum,
		reflection.KindTemplateLiteral, reflection.KindAny, reflection.KindUnknown, reflection.KindObject, reflection.KindIntersection:
		return RTCode{Code: a, Type: CodeE}
	case reflection.KindClass:
		return emitStaticClassRestore(rt, ctx, a)
	case reflection.KindObjectLiteral:
		return emitStaticObjectRestore(rt, ctx, a)
	case reflection.KindArray:
		return emitStaticArrayRestore(rt, ctx, a)
	case reflection.KindTuple:
		return emitStaticTupleRestore(rt, ctx, a)
	case reflection.KindUnion:
		return emitStaticUnionRestore(rt, ctx, a)
	}
	return RTCode{Code: "", Type: CodeNS}
}

// staticBigIntRestore is R9: the wire is a string, and one that is not an integer is left for validate.
func staticBigIntRestore(a string, ctx *EmitContext) string {
	return "(typeof " + a + " === 'string' ? (" + bigintWireRegexVar(ctx) + ".test(" + a + ") ? BigInt(" + a + ") : " + a + " as never) : " + a + " as never)"
}

func emitStaticClassRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return RTCode{Code: "(typeof " + a + " === 'string' ? " + info.Builtin + ".from(" + a + ") : " + a + " as never)", Type: CodeE}
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		return RTCode{Code: "(typeof " + a + " === 'string' ? new Date(" + a + ") : " + a + " as never)", Type: CodeE}
	case reflection.SubKindUrl:
		return RTCode{Code: "(typeof " + a + " === 'string' ? new URL(" + a + ") : " + a + " as never)", Type: CodeE}
	case reflection.SubKindMap, reflection.SubKindSet:
		return emitStaticIterableRestore(rt, ctx, a)
	case reflection.SubKindNone:
		if ctx.StaticMionClass(rt) {
			return emitStaticMionClassRestore(rt, ctx, a)
		}
		ctx.EmitDiagnostic(diagnostics.CodeStaticDataClassInstance, staticPath(a), rt.TypeName)
	}
	return RTCode{Code: "", Type: CodeNS}
}

// emitStaticMionClassRestore builds a mion class with its constructor, as the class serializer mion registers does.
func emitStaticMionClassRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	guard := "if (" + unknownKeysObjectGuard(a) + takeStaticNarrow(a, ctx) + ") {"
	members, isError := mionClassMembers(rt, ctx)
	if !isError {
		for _, ref := range objectMembers(rt) {
			if member := ctx.ResolveRef(ref); member != nil && member.Name == "headers" && member.Child != nil {
				value, ok := staticChild(member.Child, a+".headers", ctx)
				if !ok {
					return RTCode{Code: "", Type: CodeNS}
				}
				return RTCode{Code: guard + "return new " + rt.ClassRef.Name + "(" + value + ");} return " + a + " as never", Type: CodeRB}
			}
		}
		return RTCode{Code: "", Type: CodeNS}
	}
	paramsType := "RpcErrorWithPublic"
	if rt.ClassRef.Name == "TypedError" {
		paramsType = "TypedErrorParams"
	}
	var typeArgs []string
	for index, argument := range rt.Arguments {
		if index == 1 && errorDataAbsent(rt, ctx) {
			break
		}
		typeArgs = append(typeArgs, ctx.StaticTypeText(ctx.ResolveRef(argument)))
	}
	pVar := ctx.NextLocalVar("p")
	var required, optional []string
	for _, member := range members {
		if member.Name == mionErrorBrand {
			// The constructor sets the brand itself.
			continue
		}
		accessor := a + "." + member.Name
		value, ok := staticChild(member.Child, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if !member.Optional {
			required = append(required, member.Name+": "+value)
			continue
		}
		optional = append(optional, "if ("+accessor+" !== undefined) {"+pVar+"."+member.Name+" = "+value+";}")
	}
	text := paramsType
	if len(typeArgs) > 0 {
		text += "<" + strings.Join(typeArgs, ", ") + ">"
	}
	return RTCode{Code: guard + "const " + pVar + ": " + text + " = {" + strings.Join(required, ", ") + "};" + strings.Join(optional, "") +
		"return new " + rt.ClassRef.Name + "(" + pVar + ");} return " + a + " as never", Type: CodeRB}
}

// staticNarrowedChild is staticChild for a union member whose arm test is narrow: the member's own guard repeats it.
func staticNarrowedChild(child *reflection.RunType, accessor, narrow string, ctx *EmitContext) (string, bool) {
	walker := ctx.walker
	if narrow != "" {
		if walker.staticNarrow == nil {
			walker.staticNarrow = map[string]string{}
		}
		walker.staticNarrow[accessor] = narrow
		defer delete(walker.staticNarrow, accessor)
	}
	return staticChild(child, accessor, ctx)
}

// takeStaticNarrow is the arm test pending for accessor, consumed by the first guard that reads it.
func takeStaticNarrow(accessor string, ctx *EmitContext) string {
	narrow := ctx.walker.staticNarrow[accessor]
	delete(ctx.walker.staticNarrow, accessor)
	if narrow == "" {
		return ""
	}
	return " && " + narrow
}

// staticChild compiles child against accessor as an expression of its data type.
func staticChild(child *reflection.RunType, accessor string, ctx *EmitContext) (string, bool) {
	ctx.SetChildAccessor(accessor)
	code := ctx.CompileChild(child, CodeE)
	ctx.SetChildAccessor("")
	if code.Type == CodeNS {
		return "", false
	}
	if code.Code == "" {
		return accessor, true
	}
	return code.Code, true
}

// emitStaticObjectRestore rebuilds an object from its declared members, optional ones set after the literal.
func emitStaticObjectRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Code: "", Type: CodeNS}
	}
	guard := unknownKeysObjectGuard(a) + takeStaticNarrow(a, ctx)
	rVar := ctx.NextLocalVar("r")
	var required, optional []string
	for _, slot := range collectCompactDeclaredSlots(rt, ctx) {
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
		optional = append(optional, "if ("+namedPropertyPresenceTest(slot.name, a, accessor)+") {"+propertyAccessor(rVar, slot.name, slot.isSafeName)+" = "+value+";}")
	}
	var body strings.Builder
	body.WriteString("if (" + guard + ") {const " + rVar + ": " + ctx.StaticTypeText(rt) + " = {" + strings.Join(required, ", ") + "};")
	body.WriteString(strings.Join(optional, ""))
	sweep, ok := staticIndexSweep(rt, ctx, a, rVar, unsafeKeyThrow, false)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	body.WriteString(sweep)
	body.WriteString("return " + rVar + ";} return " + a + " as never")
	return RTCode{Code: body.String(), Type: CodeRB}
}

// emitStaticArrayRestore maps each item into a new typed array; an identity item keeps the array as it came.
func emitStaticArrayRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: a, Type: CodeE}
	}
	indexVar := ctx.NextLocalVar("i")
	item, ok := staticChild(rt.Child, a+"["+indexVar+"]!", ctx)
	if !ok {
		return RTCode{Code: "", Type: CodeNS}
	}
	if item == a+"["+indexVar+"]!" {
		return RTCode{Code: a, Type: CodeE}
	}
	out := ctx.NextLocalVar("a")
	return RTCode{Code: "if (Array.isArray(" + a + ")) {const " + out + ": " + staticFilledLocal(rt, ctx.StaticTypeText(rt)) + " = []; for (let " + indexVar + " = 0; " +
		indexVar + " < " + a + ".length; " + indexVar + "++) {" + out + ".push(" + item + ")} return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// emitStaticTupleRestore builds the tuple slot by slot; an optional or rest slot has no static form (step 4).
func emitStaticTupleRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	if isStaticParamsRoot(ctx, a) {
		return emitStaticParamsRestore(rt, ctx, a)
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
		value, ok := staticChild(member.Child, a+"["+strconv.Itoa(index)+"]", ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		slots = append(slots, value)
	}
	out := ctx.NextLocalVar("t")
	return RTCode{Code: "if (Array.isArray(" + a + ")) {const " + out + ": " + ctx.StaticTypeText(rt) + " = [" + strings.Join(slots, ", ") + "]; return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// emitStaticParamsRestore reads route params from their object wire into `TP_<id>`, key by key.
func emitStaticParamsRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	out := ctx.NextLocalVar("t")
	var required, after []string
	for index, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil || member.Child == nil || ctx.ResolveRef(member.Child) == nil {
			continue
		}
		key := quoteJS(strconv.Itoa(index))
		slot := a + "[" + key + "]"
		if isRestTupleMember(member) {
			items := ctx.NextLocalVar("s")
			iVar := ctx.NextLocalVar("i")
			value, ok := staticChild(member.Child, items+"["+iVar+"]!", ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			required = append(required, key+": []")
			// A rest key that is not an array is left for validate (R6).
			after = append(after, "const "+items+" = "+slot+"; if (Array.isArray("+items+")) {for (let "+iVar+" = 0; "+iVar+" < "+items+".length; "+iVar+"++) {"+
				out+"["+key+"].push("+value+");}} else if ("+items+" !== undefined) {return "+a+" as never}")
			continue
		}
		value, ok := staticChild(member.Child, slot, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		if member.Optional {
			after = append(after, "if ("+slot+" !== undefined) {"+out+"["+key+"] = "+value+";}")
			continue
		}
		required = append(required, key+": "+value)
	}
	return RTCode{Code: "if (" + unknownKeysObjectGuard(a) + ") {const " + out + ": " + ctx.walker.staticTypes.data + " = {" + strings.Join(required, ", ") + "};" +
		strings.Join(after, "") + " return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// emitStaticIterableRestore builds a Map from its `{k, v}` entry array, a Set from its item array.
func emitStaticIterableRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	isMap := rt.SubKind == reflection.SubKindMap
	indexVar := ctx.NextLocalVar("i")
	var values []string
	for index, inner := range iterableInnerTypes(rt, ctx) {
		if inner == nil {
			return RTCode{Code: "", Type: CodeNS}
		}
		accessor := a + "[" + indexVar + "]!"
		if isMap {
			accessor += [2]string{".k", ".v"}[index]
		}
		value, ok := staticChild(inner, accessor, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		values = append(values, value)
	}
	out := ctx.NextLocalVar("c")
	add, ctor := ".add(", "Set"
	if isMap {
		add, ctor = ".set(", "Map"
	}
	return RTCode{Code: "if (Array.isArray(" + a + ")) {const " + out + ": " + staticFilledLocal(rt, ctx.StaticTypeText(rt)) + " = new " + ctor + "(); for (let " + indexVar + " = 0; " +
		indexVar + " < " + a + ".length; " + indexVar + "++) {" + out + add + strings.Join(values, ", ") + ")} return " + out + ";} return " + a + " as never", Type: CodeRB}
}

// staticWireClass is the JSON class of a member's wire, what a parse form test can tell apart.
func staticWireClass(resolved *reflection.RunType) string {
	switch resolved.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral, reflection.KindBigInt:
		return "string"
	case reflection.KindNumber:
		return "number"
	case reflection.KindBoolean:
		return "boolean"
	case reflection.KindNull:
		return "null"
	case reflection.KindUndefined, reflection.KindVoid:
		return "undefined"
	case reflection.KindArray, reflection.KindTuple:
		return "array"
	case reflection.KindObjectLiteral, reflection.KindIndexSignature:
		return "object"
	case reflection.KindLiteral:
		if literalFlavour(resolved) == litBigInt {
			return "string"
		}
		return "literal"
	case reflection.KindClass:
		if _, ok := reflection.TemporalInfoBySubKind(resolved.SubKind); ok {
			return "string"
		}
		switch resolved.SubKind {
		case reflection.SubKindDate, reflection.SubKindUrl:
			return "string"
		case reflection.SubKindMap, reflection.SubKindSet:
			return "array"
		case reflection.SubKindNone:
			return "object"
		}
	}
	return ""
}

// staticWireTest is the narrowing test of one member's parse form on x, empty when it has none.
func staticWireTest(resolved *reflection.RunType, x string) string {
	switch staticWireClass(resolved) {
	case "string", "number", "boolean":
		return "typeof " + x + " === '" + staticWireClass(resolved) + "'"
	case "null":
		return x + " === null"
	case "undefined":
		return "(" + x + " === undefined || " + x + " === null)"
	case "array":
		return "Array.isArray(" + x + ")"
	case "object":
		return unknownKeysObjectGuard(x)
	case "literal":
		if literal, ok := plainLiteralJS(resolved); ok {
			return x + " === " + literal
		}
	}
	return ""
}

// staticArmsDistinct reports whether every member's test picks it alone: one array and one object member at most.
func staticArmsDistinct(members []*reflection.RunType) bool {
	seen := map[string]bool{}
	for _, member := range members {
		class := staticWireClass(member)
		switch class {
		case "":
			return false
		case "literal":
			continue
		}
		if seen[class] {
			return false
		}
		seen[class] = true
	}
	return true
}

// emitStaticUnionRestore decodes a union with real narrowing, never a cast to an arm (R3, R7).
func emitStaticUnionRestore(rt *reflection.RunType, ctx *EmitContext, a string) RTCode {
	layout := buildFlatLayout(rt, ctx)
	if len(layout.AtomicMembers) == 0 && len(layout.ObjectMembers) == 0 {
		return RTCode{Code: a, Type: CodeE}
	}
	if layout.atomicOnlyJsonIdentity() {
		return RTCode{Code: a, Type: CodeE}
	}
	if layout.AtomicNeedsTuple {
		return emitStaticEnvelopedRestore(ctx, a, layout)
	}
	return emitStaticBareRestore(ctx, a, layout)
}

// emitStaticEnvelopedRestore reads each `{i, v}` envelope's payload once into a local its own test narrows (R7).
// scriptc reads no slot already narrowed or ruled out by every index test (R8), so the last error names the whole value.
func emitStaticEnvelopedRestore(ctx *EmitContext, a string, layout FlatLayout) RTCode {
	var arms []string
	arm := func(index string, ref, resolved *reflection.RunType) bool {
		payload := ctx.NextLocalVar("p")
		value, ok := staticChild(ref, payload, ctx)
		if !ok {
			return false
		}
		head := "if (" + a + ".i === " + quoteJS(index) + ") {const " + payload + " = " + a + ".v; "
		// `object` has no wire test: its index alone picks it.
		if test := staticWireTest(resolved, payload); test != "" {
			arms = append(arms, head+"if ("+test+") return "+value+"; return "+payload+" as never}")
		} else {
			arms = append(arms, head+"return "+value+"}")
		}
		return true
	}
	for _, member := range layout.AtomicMembers {
		if !arm(strconv.Itoa(member.OriginalIndex), member.Ref, member.Resolved) {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	if len(layout.ObjectMembers) == 1 {
		if !arm("-1", layout.ObjectMembers[0].Ref, layout.ObjectMembers[0].Resolved) {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	if len(layout.ObjectMembers) > 1 {
		merged, ok := emitStaticMergedRestore(ctx, a+".v", layout)
		if !ok {
			ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
			return RTCode{Code: "", Type: CodeNS}
		}
		arms = append(arms, "if ("+a+".i === '-1') {"+merged+"}")
	}
	errVar := flatUnionDecodeErrorVar(ctx)
	// An envelope names its index like the other modes, read before the arms narrow it away; anything else is printed whole.
	index := ctx.NextLocalVar("i")
	return RTCode{Code: "if (" + unknownKeysObjectGuard(a) + ") {const " + index + " = " + a + ".i; " + strings.Join(arms, " ") + " throw new Error(" + errVar + " + " + index + ")} throw new Error(" + errVar + " + JSON.stringify(" + a + "))",
		Type: CodeRB}
}

// emitStaticMergedRestore narrows each merged key to the picked member's own wire before reading it (R4, R7).
// False when a key is sub wrapped, or two members share a key whose wires one test cannot tell apart.
func emitStaticMergedRestore(ctx *EmitContext, payload string, layout FlatLayout) (string, bool) {
	p := ctx.NextLocalVar("p")
	merged := map[string]FlatMergedProp{}
	for _, prop := range layout.MergedProps {
		merged[prop.Name] = prop
	}
	var clauses []string
	for index, member := range layout.ObjectMembers {
		test, ok := staticObjectMemberTest(layout, index, p, ctx)
		if !ok || len(liveIndexSignatures(member.Resolved, ctx)) > 0 {
			return "", false
		}
		rVar := ctx.NextLocalVar("r")
		var required, optional []string
		for _, slot := range collectCompactDeclaredSlots(member.Resolved, ctx) {
			prop, found := merged[slot.name]
			if !found || prop.HasStrippedCandidate || (prop.NeedsSubWrap && len(prop.Candidates) > 1) {
				return "", false
			}
			resolved := ctx.ResolveRef(slot.childRef)
			if resolved == nil || !staticCandidateNarrows(prop, resolved, ctx) {
				return "", false
			}
			accessor := propertyAccessor(p, slot.name, slot.isSafeName)
			value, ok := staticChild(slot.childRef, accessor, ctx)
			if !ok {
				return "", false
			}
			// The merged record holds every key optional: the test also rules out undefined. A union key's own restore
			// narrows its arms, so only undefined is left to rule out.
			test := staticWireTest(resolved, accessor)
			if test == "" {
				test = accessor + " !== undefined"
			}
			value = "(" + test + " ? " + value + " : " + accessor + " as never)"
			key := slot.name
			if !slot.isSafeName {
				key = quoteJS(slot.name)
			}
			if !slot.optional {
				required = append(required, key+": "+value)
				continue
			}
			optional = append(optional, "if ("+accessor+" !== undefined) {"+propertyAccessor(rVar, slot.name, slot.isSafeName)+" = "+value+";}")
		}
		body := "const " + rVar + ": " + ctx.StaticTypeText(member.Resolved) + " = {" + strings.Join(required, ", ") + "};" +
			strings.Join(optional, "") + "return " + rVar + ";"
		if test == "" {
			clauses = append(clauses, body)
			continue
		}
		clauses = append(clauses, "if ("+test+") {"+body+"}")
	}
	return "const " + p + " = " + payload + "; if (" + unknownKeysObjectGuard(p) + ") {" + strings.Join(clauses, " ") + "} return " + p + " as never", true
}

// staticCandidateNarrows reports a merged key only one member declares, or whose other candidates sharing resolved's
// JSON class share its wire too.
func staticCandidateNarrows(prop FlatMergedProp, resolved *reflection.RunType, ctx *EmitContext) bool {
	if len(prop.Candidates) < 2 {
		return true
	}
	class := staticWireClass(resolved)
	if class == "" {
		return false
	}
	own, ok := ctx.StaticWireText(resolved, WireParse)
	if !ok {
		return false
	}
	for _, candidate := range prop.Candidates {
		if candidate.Resolved == nil || candidate.Resolved == resolved || staticWireClass(candidate.Resolved) != class || class == "literal" {
			continue
		}
		if text, ok := ctx.StaticWireText(candidate.Resolved, WireParse); !ok || text != own {
			return false
		}
	}
	return true
}

// emitStaticBareRestore narrows atomic members by JSON class, object members by discriminant or a key only they declare.
func emitStaticBareRestore(ctx *EmitContext, a string, layout FlatLayout) RTCode {
	members := make([]*reflection.RunType, 0, len(layout.AtomicMembers))
	for _, member := range layout.AtomicMembers {
		members = append(members, member.Resolved)
	}
	if len(layout.ObjectMembers) > 0 {
		members = append(members, layout.ObjectMembers[0].Resolved)
	}
	if !staticArmsDistinct(members) {
		ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
		return RTCode{Code: "", Type: CodeNS}
	}
	var clauses []string
	for _, member := range layout.AtomicMembers {
		value, ok := staticChild(member.Ref, a, ctx)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		clauses = append(clauses, "if ("+staticWireTest(member.Resolved, a)+") return "+value+";")
	}
	if len(layout.ObjectMembers) > 0 {
		var objectArms []string
		for index, member := range layout.ObjectMembers {
			test, ok := staticObjectMemberTest(layout, index, a, ctx)
			if !ok {
				ctx.EmitDiagnostic(diagnostics.CodeStaticDataUnionOverlap, staticPath(a))
				return RTCode{Code: "", Type: CodeNS}
			}
			value, ok := staticNarrowedChild(member.Ref, a, test, ctx)
			if !ok {
				return RTCode{Code: "", Type: CodeNS}
			}
			if test == "" {
				objectArms = append(objectArms, "return "+value+";")
				continue
			}
			objectArms = append(objectArms, "if ("+test+") return "+value+";")
		}
		clauses = append(clauses, "if ("+unknownKeysObjectGuard(a)+") {"+strings.Join(objectArms, " ")+"}")
	}
	return RTCode{Code: strings.Join(clauses, " ") + " return " + a + " as never", Type: CodeRB}
}

// staticObjectMemberTest narrows an object member by discriminant or own key (`'k' in a`); false when neither works.
func staticObjectMemberTest(layout FlatLayout, index int, a string, ctx *EmitContext) (string, bool) {
	if len(layout.ObjectMembers) == 1 {
		return "", true
	}
	member := layout.ObjectMembers[index].Resolved
	if layout.HasDiscriminant {
		for _, child := range objectMembers(member) {
			prop := ctx.ResolveRef(child)
			if prop == nil || prop.Name != layout.DiscName || prop.Child == nil {
				continue
			}
			if literal, ok := plainLiteralJS(ctx.ResolveRef(prop.Child)); ok {
				return layout.discAccessor(a) + " === " + literal, true
			}
		}
	}
	for _, name := range staticDeclaredNames(member, ctx) {
		unique := true
		for other, sibling := range layout.ObjectMembers {
			if other != index && staticDeclares(sibling.Resolved, name, ctx) {
				unique = false
				break
			}
		}
		if unique {
			return quoteJS(name) + " in " + a, true
		}
	}
	return "", false
}

func staticDeclaredNames(rt *reflection.RunType, ctx *EmitContext) []string {
	var names []string
	for _, child := range objectMembers(rt) {
		if prop := ctx.ResolveRef(child); prop != nil && (prop.Kind == reflection.KindProperty || prop.Kind == reflection.KindPropertySignature) && !prop.Optional {
			names = append(names, prop.Name)
		}
	}
	return names
}

func staticDeclares(rt *reflection.RunType, name string, ctx *EmitContext) bool {
	for _, child := range objectMembers(rt) {
		if prop := ctx.ResolveRef(child); prop != nil && prop.Name == name {
			return true
		}
	}
	return false
}

// staticPath is a diagnostic's member path for accessor: the root accessor `v` reads `<root>`.
func staticPath(accessor string) string {
	path := strings.TrimPrefix(strings.TrimPrefix(accessor, "v"), ".")
	if path == "" {
		return "<root>"
	}
	return path
}
