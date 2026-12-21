package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Custom class-serializer plumbing shared by the JSON emitter families, for a plain user class
// (KindClass + SubKindNone) only: builtins (Date / Map / Set / RegExp / nonSerializable) are dispatched on
// SubKind before the SubKindNone arm. The factory looks the entry up through
// `utl.getClassSerializer(<rt.ID>, <rt.TypeName>)`, exact instantiation id first, class name as fallback;
// generics are erased at runtime, so the name is what lets one registration cover every `RpcError<…>`
// instantiation, and both literals are build-time strings, so the pairing is minification-stable.
//
// Both handler halves are OPTIONAL, which shapes the emitted branches:
//   - Encode routes through `entry.serialize` ONLY when present; a registered class without one encodes
//     structurally, identical to an unregistered one, so decode can recurse that same wire shape.
//   - Decode rebuilds through classRebuild from the DECLARED props, never the wire keys, so an undeclared key
//     (own `__proto__` included) never lands on the instance.
//   - Without a custom `serialize`, decode runs the structural decode first (to recurse nested props) and
//     only then reconstructs; with one, the handler owns the wire shape and decode skips the recurse.
//
// `userClassName(rt)` is the ROUTABILITY GATE, NOT the registry key: an anonymous class (TS names it with
// the 0xFE InternalSymbolName prefix) cannot be passed to registerClassSerializer, so it stays structural.

// userClassName returns rt.TypeName, or "" for an anonymous class; "" tells callers to emit the
// structural shape with no registry branch.
func userClassName(rt *reflection.RunType) string {
	if rt == nil {
		return ""
	}
	name := rt.TypeName
	if name == "" {
		return ""
	}
	// TS synthesises internal symbol names ("\xfeclass", "\xfeobject") for anonymous declarations, all
	// starting with the InternalSymbolName byte 0xFE; no user could pass one to registerClassSerializer.
	if name[0] == 0xFE {
		return ""
	}
	return name
}

// ClassRegistration is a registerClassSerializer call as scriptc's class arms read it; unregistered ones stay structural.
type ClassRegistration struct {
	// HasSerialize says the handler declares `serialize`: encode calls it and decode hands it the raw wire.
	HasSerialize bool
	// SerializeOptional says the handler's type declares `serialize` optional, so it may be absent when register runs.
	SerializeOptional bool
	// HasDeserialize says the handler declares `deserialize`; without it the class is built with `new cls()`.
	HasDeserialize bool
	// SerializeID is the type id of the stated wire type `W`, "" when `W` is `any` / `unknown`.
	SerializeID string
	// TypeImport is the type-only import naming the class as ClassRef(id), from a module one directory under the gen root.
	TypeImport string
}

// ClassRef is the local name the t/ and h/ modules import a registered class under.
func ClassRef(typeID string) string {
	return "C_" + typeID
}

// ClassDataRef names a registered class's data type: its declared properties, as decode restores them.
func ClassDataRef(typeID string) string {
	return constants.ClassDataRefPrefix + typeID
}

// ClassHandlerRef names a registered class's typed handler: `.ser(v)` and `.des(data)`.
func ClassHandlerRef(typeID string) string {
	return constants.ClassHandlerRefPrefix + typeID
}

// ClassHandlerRefsIn lists the type ids whose handler `__rtcs_<id>` text names.
func ClassHandlerRefsIn(text string) []string {
	return prefixedRefsIn(text, constants.ClassHandlerRefPrefix)
}

// ClassDataRefsIn lists the type ids whose data type `D_<id>` text names.
func ClassDataRefsIn(text string) []string {
	return prefixedRefsIn(text, constants.ClassDataRefPrefix)
}

// registryClassName is "" under static-class-handlers: a registered class calls its typed handler.
func registryClassName(rt *reflection.RunType, ctx *EmitContext) string {
	if ctx.Profile().StaticClassHandlers() {
		return ""
	}
	return userClassName(rt)
}

// scriptcClassReg is a class's registration; false for an unregistered class or without static class handlers.
func scriptcClassReg(rt *reflection.RunType, ctx *EmitContext) (ClassRegistration, bool) {
	if rt == nil || rt.SubKind != reflection.SubKindNone || userClassName(rt) == "" {
		return ClassRegistration{}, false
	}
	return ctx.ClassRegistration(rt.ID)
}

func classSerializeExpr(rt *reflection.RunType, v string) string {
	return ClassHandlerRef(rt.ID) + ".ser(" + v + ")"
}

func classDeserializeExpr(rt *reflection.RunType, v string) string {
	return classDeserializeCode(rt, textExpr(v)).Src()
}

func classDeserializeCode(rt *reflection.RunType, v RTCode) RTCode {
	return wrapped(ClassHandlerRef(rt.ID)+".des(", v, ")", CodeE)
}

// classSerializerLookup returns the local name holding the custom serializer for typeID plus the inline
// refresh statement. Both lookup literals come from the build, never from runtime `cls.name`, so the
// pairing is minification-stable; same-name collisions degrade to exact-id-only in the registry (see
// classSerializerRegistry.ts).
//
// The entry is cached in the CLOSURE and re-looked-up only when the registry epoch moves, so a hot loop
// pays one int compare instead of a Map lookup, yet `registerClassSerializer` / `unregister` / `clear`
// still take effect immediately (they bump `utl.csEpoch()`, so the next guard misses). Shapes:
//
//	closure:  let cs_<id>, cs_<id>_ep = -1
//	per-call: if (cs_<id>_ep !== utl.csEpoch()) { cs_<id> = utl.getClassSerializer('<id>', '<className>'); cs_<id>_ep = utl.csEpoch(); }
func classSerializerLookup(ctx *EmitContext, typeID string, className string) (varName string, decl string) {
	varName = "cs_" + sanitizeIdent(typeID)
	epVar := varName + "_ep"
	ctx.SetContextItem("csvar_"+typeID, "let "+varName+", "+epVar+" = -1")
	decl = "if (" + epVar + " !== utl.csEpoch()) { " + varName + " = utl.getClassSerializer(" + quoteJS(typeID) + ", " + quoteJS(className) + "); " + epVar + " = utl.csEpoch(); }"
	return varName, decl
}

// wrapPrepareWithClassSerializer wraps the structural prepareForJson body (mutate-in-place `pj`) in a
// runtime registry branch:
//
//	if (cs_<id> && cs_<id>.serialize) { v = cs_<id>.serialize(v) } else { <structural> }
//
// Anonymous classes return the structural body unchanged. CodeNS propagates: the registry cannot rescue a
// structurally un-encodable shape, since the fallback IS the structural behaviour.
func wrapPrepareWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	if registration, ok := scriptcClassReg(rt, ctx); ok {
		if !registration.HasSerialize {
			return structural
		}
		return RTCode{Node: textNode(v + " = " + classSerializeExpr(rt, v)), Type: CodeS}
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	var branch codeBuilder
	branch.text(decl + ";if (" + csVar + " && " + csVar + ".serialize) {" + v + " = " + csVar + ".serialize(" + v + ")}")
	if !structural.IsEmpty() {
		branch.text(" else {")
		branch.code(structural)
		branch.text("}")
	}
	return branch.done(CodeS)
}

// wrapSafeWithClassSerializer wraps the structural prepareForJsonClone body (the non-mutating `pjs` clone
// family) in a runtime registry branch; the structural emit produces a NEW value (CodeE or CodeRB):
//
//	if (cs_<id> && cs_<id>.serialize) return cs_<id>.serialize(v); <structural-returning-body>
//
// Anonymous classes return the structural body unchanged. CodeNS propagates.
func wrapSafeWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	return ctx.codeForWalker(classSafeCloneCode(rt, ctx, v, structural))
}

// classSafeCloneCode is wrapSafeWithClassSerializer's node form.
func classSafeCloneCode(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	if registration, ok := scriptcClassReg(rt, ctx); ok {
		if !registration.HasSerialize {
			return structural
		}
		return RTCode{Node: textNode("return " + classSerializeExpr(rt, v)), Type: CodeRB}
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	var wrap codeBuilder
	wrap.text(decl + ";if (" + csVar + " && " + csVar + ".serialize) return " + csVar + ".serialize(" + v + "); ")
	// Normalise to a self-returning statement so the whole thing is one CodeRB block; an empty clone is the identity.
	switch {
	case structural.IsEmpty():
		if structural.Type != CodeRB {
			wrap.text("return " + v)
		}
	case structural.Type == CodeRB:
		wrap.code(structural)
	default:
		wrap.text("return ")
		wrap.code(structural)
	}
	return wrap.done(CodeRB)
}

// wrapRestoreWithClassSerializer gates the structural restoreFromJsonMutate body (`rj`, rebinds `v`) on the registry.
// A custom `serialize` owns the wire, maybe not the declared props, so its decode skips the structural recurse.
func wrapRestoreWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	return ctx.codeForWalker(classRestoreCode(rt, ctx, v, structural))
}

// classRestoreCode is wrapRestoreWithClassSerializer's node form.
func classRestoreCode(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	if registration, ok := scriptcClassReg(rt, ctx); ok {
		return scriptcClassRestoreCode(rt, ctx, registration, v, structural)
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	var restore codeBuilder
	restore.text(decl + ";")
	restore.code(structuralUnlessSerializeCode(csVar, structural))
	restore.text("if (" + csVar + ") {" + classRebuild(rt, ctx, csVar, v) + "}")
	return restore.done(CodeS)
}

// structuralUnlessSerialize is structuralUnlessSerializeCode over text, for parse.
func structuralUnlessSerialize(csVar string, structural string) string {
	return structuralUnlessSerializeCode(csVar, RTCode{Node: textNode(structural), Type: CodeS}).Src()
}

// structuralUnlessSerializeCode runs the structural decode only when no custom `serialize` owns the wire.
func structuralUnlessSerializeCode(csVar string, structural RTCode) RTCode {
	if structural.IsEmpty() {
		return RTCode{Type: CodeS}
	}
	return wrapped("if (!"+csVar+" || !"+csVar+".serialize) {", structural, "}", CodeS)
}

// classRebuild rebinds v to the class instance.
// Named writes only: a computed-key write makes every scriptc class method dynamic (computed-write-class-dispatch).
func classRebuild(rt *reflection.RunType, ctx *EmitContext, csVar string, v string) string {
	instance := ctx.NextLocalVar("ci")
	var body strings.Builder
	body.WriteString("if (" + csVar + ".deserialize) " + v + " = " + csVar + ".deserialize(" + v + "); else {")
	body.WriteString("const " + instance + ctx.walker.tsAnn(": any") + " = utl.newClassInstance(" + csVar + ");")
	for _, key := range rebuildKeyNames(rt, ctx) {
		safe := reflection.IsSafeName(key)
		value := propertyAccessor(v, key, safe)
		body.WriteString("if (" + value + " !== undefined) " + propertyAccessor(instance, key, safe) + " = " + value + ";")
	}
	body.WriteString(v + " = " + instance + "}")
	return body.String()
}

// rebuildKeyNames lists the declared properties a rebuild writes.
func rebuildKeyNames(rt *reflection.RunType, ctx *EmitContext) []string {
	names, _ := collectObjectChildNames(rt, ctx)
	return writableKeyNames(rt, ctx, dedupSortStrings(names))
}

// scriptcClassRebuild is scriptcClassRebuildCode over text, for parse.
func scriptcClassRebuild(rt *reflection.RunType, registration ClassRegistration, v string, structural string) string {
	return scriptcClassRebuildCode(rt, registration, v, RTCode{Node: textNode(structural), Type: CodeS}).Src()
}

// scriptcClassRebuildCode: without serialize, the structural decode runs first to restore nested props.
func scriptcClassRebuildCode(rt *reflection.RunType, registration ClassRegistration, v string, structural RTCode) RTCode {
	rebuild := v + " = " + classDeserializeExpr(rt, v)
	if registration.HasSerialize || structural.IsEmpty() {
		return RTCode{Node: textNode(rebuild), Type: CodeS}
	}
	return wrapped("", fullStopCode(structural), rebuild, CodeS)
}

// scriptcClassRestore is scriptcClassRestoreCode over text, printed, for parse.
func scriptcClassRestore(rt *reflection.RunType, ctx *EmitContext, registration ClassRegistration, v string, structural string) RTCode {
	code := scriptcClassRestoreCode(rt, ctx, registration, v, RTCode{Node: textNode(structural), Type: CodeS})
	return RTCode{Code: code.Src(), Type: code.Type}
}

// scriptcClassRestoreCode returns the handler's instance directly at a typed-result root, never through the untyped `v`.
func scriptcClassRestoreCode(rt *reflection.RunType, ctx *EmitContext, registration ClassRegistration, v string, structural RTCode) RTCode {
	rebuild := scriptcClassRebuildCode(rt, registration, v, structural)
	if ctx.walker == nil || len(ctx.walker.Stack) != 1 || !ctx.walker.returnsRegisteredClass() {
		return rebuild
	}
	// The cut changes the text, so the rebuild joins as finished text.
	prefix, _ := strings.CutSuffix(rebuild.Src(), v+" = "+classDeserializeExpr(rt, v))
	return RTCode{Node: textNode(prefix + "return " + classDeserializeExpr(rt, v) + ";"), Type: CodeRB}
}

// sanitizeIdent maps an arbitrary name to a JS-identifier-safe token for a generated local variable,
// collapsing non-identifier characters to "_" so an odd class name cannot produce invalid JS.
func sanitizeIdent(name string) string {
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
		isDigit := c >= '0' && c <= '9'
		if isAlpha || (isDigit && i > 0) {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "_"
	}
	return string(out)
}
