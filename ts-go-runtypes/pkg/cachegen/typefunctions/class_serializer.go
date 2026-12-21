package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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

func classDeserializeExpr(rt *reflection.RunType, v RTCode) RTCode {
	return wrapped(ClassHandlerRef(rt.ID)+".des(", v, ")", CodeE)
}

// classSerializerLookup returns the slot holding the custom serializer for typeID plus the inline refresh
// statement. Both lookup literals come from the build, never from runtime `cls.name`, so the
// pairing is minification-stable; same-name collisions degrade to exact-id-only in the registry (see
// classSerializerRegistry.ts).
//
// The entry is cached in the CLOSURE and re-looked-up only when the registry epoch moves, so a hot loop
// pays one int compare instead of a Map lookup, yet `registerClassSerializer` / `unregister` / `clear`
// still take effect immediately (they bump `utl.csEpoch()`, so the next guard misses). Shapes:
//
//	closure:  let cs_<id>, cs_<id>_ep = -1
//	per-call: if (cs_<id>_ep !== utl.csEpoch()) { cs_<id> = utl.getClassSerializer('<id>', '<className>'); cs_<id>_ep = utl.csEpoch(); }
func classSerializerLookup(ctx *EmitContext, typeID string, className string) (slot, refresh *codenode.Node) {
	return epochSlotLookup(ctx, "cs_", typeID, className)
}

// epochSlotLookup's prefix keeps two slots of one class apart.
func epochSlotLookup(ctx *EmitContext, prefix, typeID, className string) (slot, refresh *codenode.Node) {
	slot, epoch := ctx.hoistEpochSlot(prefix + sanitizeIdent(typeID))
	var lookup codenode.Builder
	lookup.Text("if (")
	lookup.Node(epoch)
	lookup.Text(" !== utl.csEpoch()) { ")
	lookup.Node(slot)
	lookup.Text(" = utl.getClassSerializer(", quoteJS(typeID), ", ", quoteJS(className), "); ")
	lookup.Node(epoch)
	lookup.Text(" = utl.csEpoch(); }")
	return slot, lookup.Done()
}

// whenSerializes writes `if (<slot> && <slot>.serialize) `.
func (builder *codeBuilder) whenSerializes(slot *codenode.Node) {
	builder.text("if (")
	builder.node(slot)
	builder.text(" && ")
	builder.node(slot)
	builder.text(".serialize) ")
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
	slot, refresh := classSerializerLookup(ctx, rt.ID, className)
	var branch codeBuilder
	branch.node(refresh)
	branch.text(";")
	branch.whenSerializes(slot)
	branch.text("{", v, " = ")
	branch.node(slot)
	branch.text(".serialize(", v, ")}")
	if !structural.IsEmpty() {
		branch.text(" else {")
		branch.code(structural)
		branch.text("}")
	}
	return branch.done(CodeS)
}

// classSafeCloneCode tries the registry's `serialize(v)` before the structural clone; anonymous classes skip it.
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
	slot, refresh := classSerializerLookup(ctx, rt.ID, className)
	var wrap codeBuilder
	wrap.node(refresh)
	wrap.text(";")
	wrap.whenSerializes(slot)
	wrap.text("return ")
	wrap.node(slot)
	wrap.text(".serialize(", v, "); ")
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

// classRestoreCode gates the structural restoreFromJsonMutate body (`rj`, rebinds `v`) on the registry.
// A custom `serialize` owns the wire, maybe not the declared props, so its decode skips the structural recurse.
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
	slot, refresh := classSerializerLookup(ctx, rt.ID, className)
	var restore codeBuilder
	restore.node(refresh)
	restore.text(";")
	restore.structuralUnlessSerialize(slot, structural)
	restore.ifNode(slot)
	restore.text("{")
	restore.classRebuild(rt, ctx, slot, v)
	restore.text("}")
	return restore.done(CodeS)
}

// structuralUnlessSerialize runs the structural decode only when no custom `serialize` owns the wire.
func (builder *codeBuilder) structuralUnlessSerialize(slot *codenode.Node, structural RTCode) {
	if structural.IsEmpty() {
		return
	}
	builder.text("if (!")
	builder.node(slot)
	builder.text(" || !")
	builder.node(slot)
	builder.text(".serialize) {")
	builder.code(structural)
	builder.text("}")
}

// classRebuild rebinds v to the class instance.
// Named writes only: a computed-key write makes every scriptc class method dynamic (computed-write-class-dispatch).
func (builder *codeBuilder) classRebuild(rt *reflection.RunType, ctx *EmitContext, slot *codenode.Node, v string) {
	instance := ctx.NextLocalVar("ci")
	builder.text("if (")
	builder.node(slot)
	builder.text(".deserialize) ", v, " = ")
	builder.node(slot)
	builder.text(".deserialize(", v, "); else {const ", instance, ctx.walker.tsAnn(": any"), " = utl.newClassInstance(")
	builder.node(slot)
	builder.text(");")
	for _, key := range rebuildKeyNames(rt, ctx) {
		safe := reflection.IsSafeName(key)
		value := propertyAccessor(v, key, safe)
		builder.text("if (", value, " !== undefined) ", propertyAccessor(instance, key, safe), " = ", value, ";")
	}
	builder.text(v, " = ", instance, "}")
}

// rebuildKeyNames lists the declared properties a rebuild writes.
func rebuildKeyNames(rt *reflection.RunType, ctx *EmitContext) []string {
	names, _ := collectObjectChildNames(rt, ctx)
	return writableKeyNames(rt, ctx, dedupSortStrings(names))
}

// scriptcClassRebuildCode: without serialize, the structural decode runs first to restore nested props.
func scriptcClassRebuildCode(rt *reflection.RunType, registration ClassRegistration, v string, structural RTCode) RTCode {
	return scriptcClassStructuralThen(registration, structural, wrapped(v+" = ", classDeserializeExpr(rt, textExpr(v)), "", CodeS))
}

// scriptcClassRestoreCode returns the handler's instance directly at a typed-result root, never through the untyped `v`.
func scriptcClassRestoreCode(rt *reflection.RunType, ctx *EmitContext, registration ClassRegistration, v string, structural RTCode) RTCode {
	if ctx.walker == nil || len(ctx.walker.Stack) != 1 || !ctx.walker.returnsRegisteredClass() {
		return scriptcClassRebuildCode(rt, registration, v, structural)
	}
	return scriptcClassStructuralThen(registration, structural, wrapped("return ", classDeserializeExpr(rt, textExpr(v)), ";", CodeRB))
}

// scriptcClassStructuralThen runs the structural decode first only when the class has no serialize of its own.
func scriptcClassStructuralThen(registration ClassRegistration, structural, rebuild RTCode) RTCode {
	if registration.HasSerialize || structural.IsEmpty() {
		return rebuild
	}
	var code codeBuilder
	code.code(fullStopCode(structural))
	code.code(rebuild)
	return code.done(rebuild.Type)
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
