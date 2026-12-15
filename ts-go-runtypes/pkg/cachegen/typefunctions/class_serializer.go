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
//   - Decode always rebuilds through classRebuild: `entry.deserialize` when registered, otherwise
//     `utl.newClassInstance(cs_<id>)` (data-class-constructor-failed when `new cls()` throws) and one named
//     write per DECLARED property. Driven by the type, never by the wire keys, so an undeclared key (own
//     `__proto__` included) never lands on the instance, and no computed-key write exists (scriptc bug 30).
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
	return ClassHandlerRef(rt.ID) + ".des(" + v + ")"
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
		return RTCode{Code: v + " = " + classSerializeExpr(rt, v), Type: CodeS}
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	elseBody := structural.Code
	branch := decl + ";if (" + csVar + " && " + csVar + ".serialize) {" + v + " = " + csVar + ".serialize(" + v + ")}"
	if elseBody != "" {
		branch += " else {" + elseBody + "}"
	}
	return RTCode{Code: branch, Type: CodeS}
}

// wrapSafeWithClassSerializer wraps the structural prepareForJsonClone body (the non-mutating `pjs` clone
// family) in a runtime registry branch; the structural emit produces a NEW value (CodeE or CodeRB):
//
//	if (cs_<id> && cs_<id>.serialize) return cs_<id>.serialize(v); <structural-returning-body>
//
// Anonymous classes return the structural body unchanged. CodeNS propagates.
func wrapSafeWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	if registration, ok := scriptcClassReg(rt, ctx); ok {
		if !registration.HasSerialize {
			return structural
		}
		return RTCode{Code: "return " + classSerializeExpr(rt, v), Type: CodeRB}
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	// Normalise to a self-returning statement so the whole thing is one CodeRB block; an empty clone is
	// the identity, `return v`.
	structuralReturn := structural.Code
	if structural.Type != CodeRB {
		expr := structural.Code
		if expr == "" {
			expr = v
		}
		structuralReturn = "return " + expr
	}
	body := decl + ";if (" + csVar + " && " + csVar + ".serialize) return " + csVar + ".serialize(" + v + "); " + structuralReturn
	return RTCode{Code: body, Type: CodeRB}
}

// wrapRestoreWithClassSerializer wraps the structural restoreFromJsonMutate body (`rj`, rebinds `v`) in a
// runtime registry branch:
//
//	if (!cs_<id> || !cs_<id>.serialize) {<structural>} if (cs_<id>) {<classRebuild>}
//
// A custom `serialize` owns the wire shape (possibly not the declared props), so its decode hands the raw
// value straight to the rebuild with no structural recurse. Anonymous classes return the structural body
// unchanged. CodeNS propagates.
func wrapRestoreWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v string, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	if registration, ok := scriptcClassReg(rt, ctx); ok {
		return scriptcClassRestore(rt, ctx, registration, v, structural.Code)
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	csVar, decl := classSerializerLookup(ctx, rt.ID, className)
	return RTCode{Code: decl + ";" + structuralUnlessSerialize(csVar, structural.Code) + "if (" + csVar + ") {" + classRebuild(rt, ctx, csVar, v) + "}", Type: CodeS}
}

// structuralUnlessSerialize runs the structural decode only when no custom `serialize` owns the wire.
func structuralUnlessSerialize(csVar string, structural string) string {
	if structural == "" {
		return ""
	}
	return "if (!" + csVar + " || !" + csVar + ".serialize) {" + structural + "}"
}

// classRebuild rebinds v to the class instance: the registered `deserialize`, else a bare instance given each
// declared writable property by name. Named writes keep the shared runtime free of a computed-key write, which
// scriptc 0.5.1 turns into a dynamic call of every class method in the program (bug 30).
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

// rebuildKeyNames lists the declared properties a rebuild writes: sorted RT children minus setter-less accessors.
func rebuildKeyNames(rt *reflection.RunType, ctx *EmitContext) []string {
	names, _ := collectObjectChildNames(rt, ctx)
	return writableKeyNames(rt, ctx, dedupSortStrings(names))
}

// scriptcClassRebuild rebinds v to the class; without serialize the structural decode runs first to restore nested props.
func scriptcClassRebuild(rt *reflection.RunType, registration ClassRegistration, v string, structural string) string {
	rebuild := v + " = " + classDeserializeExpr(rt, v)
	if registration.HasSerialize || structural == "" {
		return rebuild
	}
	return terminated(structural) + rebuild
}

// scriptcClassRestore returns the handler's instance directly at a typed-result root, never through the untyped `v`.
func scriptcClassRestore(rt *reflection.RunType, ctx *EmitContext, registration ClassRegistration, v string, structural string) RTCode {
	rebuild := scriptcClassRebuild(rt, registration, v, structural)
	if ctx.walker == nil || len(ctx.walker.Stack) != 1 || !ctx.walker.returnsRegisteredClass() {
		return RTCode{Code: rebuild, Type: CodeS}
	}
	prefix, _ := strings.CutSuffix(rebuild, v+" = "+classDeserializeExpr(rt, v))
	return RTCode{Code: prefix + "return " + classDeserializeExpr(rt, v) + ";", Type: CodeRB}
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
