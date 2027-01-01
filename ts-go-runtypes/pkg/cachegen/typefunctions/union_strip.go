package typefunctions

import (
	"cmp"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_strip.go projects a union's member list to its DataOnly view for the emit layer, so `Date | symbol`
// serializes and validates as `Date`. The drop is emit-time only: the union RunType, and reflection via
// getRunType, keeps every member, so the side-channel still describes the real source type. When EVERY
// member is stripped the projection is `never`, and dataOnlyUnionMembers returns the ORIGINAL list so the
// emitter still reaches a CodeNS leaf and renders the alwaysThrow factory: one fallback, no per-emitter change.

// nonDataOf is reflection.NonDataOf with the walk's own ref resolution.
func nonDataOf(resolved *reflection.RunType, ctx *EmitContext) reflection.NonData {
	return reflection.NonDataOf(resolved, ctxResolver(ctx))
}

func ctxResolver(ctx *EmitContext) RefResolver {
	if ctx == nil {
		return nil
	}
	return ctx.ResolveRef
}

// valueNonData is reflection.ValueNonData with the walk's own ref resolution.
func valueNonData(resolved *reflection.RunType, ctx *EmitContext) reflection.NonData {
	return reflection.ValueNonData(resolved, ctxResolver(ctx))
}

// isStrippedUnionMember reports a value no family writes, skipped wherever it can be (reflection.ValueNonData).
// removeUnknownKeys skips only a value that is itself non-data (reflection.NonDataOf).
func isStrippedUnionMember(resolved *reflection.RunType, ctx *EmitContext) bool {
	if ctx.keepsNestedNonData() {
		return nonDataOf(resolved, ctx) != reflection.Data
	}
	return valueNonData(resolved, ctx) != reflection.Data
}

// isCallableValue reports a value DataOnly strips as a function, an interface with a call signature included.
func isCallableValue(resolved *reflection.RunType, ctx *EmitContext) bool {
	return nonDataOf(resolved, ctx) == reflection.NonDataFunction
}

// strippedPropertyDrop reports whether a property drops with a note while the object serializes: `{a: symbol}` and
// `{a: symbol[]}` both become `{}`.
func strippedPropertyDrop(resolved *reflection.RunType, name string, ctx *EmitContext) bool {
	// A name that can never be a property drops whatever its value is (reflection.UnsafePropertyNames).
	if reflection.IsUnsafePropertyName(name) {
		ctx.EmitDiagnosticSlot(SlotUnsafeNamePropDropped, name)
		return true
	}
	if reflection.IsSymbolKeyedName(name) {
		ctx.EmitDiagnosticSlot(SlotSymbolKeyedDropped, reflection.SymbolKeyLabel(name))
		return true
	}
	if !isStrippedUnionMember(resolved, ctx) {
		return false
	}
	if resolved.Kind == reflection.KindNever {
		return !ctx.refusesNever()
	}
	if isCallableValue(resolved, ctx) {
		ctx.EmitDiagnosticSlot(SlotFunctionPropDropped, name)
	} else {
		ctx.EmitDiagnosticSlot(SlotNonSerializablePropDropped, nonDataDropArgs(name, resolved, ctx)...)
	}
	return true
}

// nonDataDropArgs is a non-data drop note's args: the member's label, then why its value holds no data.
// removeUnknownKeys' note names only the member.
func nonDataDropArgs(label string, resolved *reflection.RunType, ctx *EmitContext) []string {
	if ctx.keepsNestedNonData() {
		return []string{label}
	}
	return []string{label, nonDataReason(resolved, ctx.ResolveRef)}
}

// indexSignatureValueDrop reports whether an index signature's value carries no data, dropped with the family's note.
func indexSignatureValueDrop(signature, resolved *reflection.RunType, ctx *EmitContext) bool {
	if !isStrippedUnionMember(resolved, ctx) {
		return false
	}
	if resolved.Kind == reflection.KindNever {
		return !ctx.refusesNever()
	}
	if isCallableValue(resolved, ctx) {
		ctx.EmitDiagnosticSlot(SlotFunctionPropDropped, indexSignatureText(signature, ctx.ResolveRef))
	} else {
		ctx.EmitDiagnosticSlot(SlotNonSerializablePropDropped, nonDataDropArgs(indexSignatureText(signature, ctx.ResolveRef), resolved, ctx)...)
	}
	return true
}

// symbolKeyedIndexSignatureDrop reports a `[key: symbol]` signature, dropped with the family's symbol-key note.
func symbolKeyedIndexSignatureDrop(signature *reflection.RunType, ctx *EmitContext) bool {
	if !isSymbolKeyedIndexSig(signature, ctx) {
		return false
	}
	ctx.EmitDiagnosticSlot(SlotSymbolKeyedDropped, "[key: symbol]")
	return true
}

// strippedMemberLabel names a dropped union member for its Warning's {0}, in the user's type vocabulary; an arm that
// only holds non-data, like an object whose every member is dropped, adds why.
func strippedMemberLabel(resolved *reflection.RunType, ctx *EmitContext) string {
	if valueNonData(resolved, ctx) == reflection.Data {
		return "value"
	}
	label := nonDataTypeLabel(resolved, ctx.ResolveRef)
	if nonDataOf(resolved, ctx) == reflection.Data {
		label += " (" + nonDataReason(resolved, ctx.ResolveRef) + ")"
	}
	return label
}

// dataOnlyUnionMembers returns the union's member refs with DataOnly-stripped members removed.
// Refs are kept as-is, so the surviving slice keeps a gap-free order that doubles as the `[idx, value]`
// wire index on both encode and decode. Removing every member means the projection is `never`, so the
// ORIGINAL list is returned to preserve the alwaysThrow path (see the file header).
// A genuine drop raises a build-time Warning via SlotUnionMemberDropped, mirroring the property-drop
// warnings (validate-function-property-dropped etc.) so the silent projection is visible. The walker's dedup-by-code collapses it to
// one diagnostic per family per walk; unknown-keys emitters register no code, so the slot is a no-op there.
func dataOnlyUnionMembers(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	survivors := unionSurvivors(rt, ctx)
	children := rt.SafeUnionChildren
	if len(children) == 0 {
		children = rt.Children
	}
	if len(survivors) == len(children) {
		return survivors
	}
	var droppedLabels []string
	for _, ref := range children {
		if resolved := ctx.ResolveRef(ref); isStrippedUnionMember(resolved, ctx) {
			droppedLabels = append(droppedLabels, strippedMemberLabel(resolved, ctx))
		}
	}
	ctx.EmitDiagnosticSlot(SlotUnionMemberDropped, strings.Join(droppedLabels, ", "))
	return survivors
}

// unionSurvivors is dataOnlyUnionMembers with no diagnostic.
func unionSurvivors(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	children := rt.SafeUnionChildren
	if len(children) == 0 {
		children = rt.Children
	}
	strippedCount := 0
	for _, ref := range children {
		if isStrippedUnionMember(ctx.ResolveRef(ref), ctx) {
			strippedCount++
		}
	}
	// Nothing stripped: return the ORIGINAL slice, byte-identical to the pre-DataOnly behaviour.
	// All stripped (DataOnly = never): also the original, so the emitter reaches a CodeNS leaf and
	// renders the alwaysThrow factory.
	if strippedCount == 0 || strippedCount == len(children) {
		return children
	}
	survivors := make([]*reflection.RunType, 0, len(children)-strippedCount)
	for _, ref := range children {
		if !isStrippedUnionMember(ctx.ResolveRef(ref), ctx) {
			survivors = append(survivors, ref)
		}
	}
	return survivors
}

// nonDataTypeLabel names a value the way the user wrote it: its declared name, else its kind.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func nonDataTypeLabel(node *reflection.RunType, resolve RefResolver) string {
	if node == nil {
		return "value"
	}
	switch node.Kind {
	case reflection.KindFunction, reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature:
		return "function"
	case reflection.KindSymbol:
		return "symbol"
	case reflection.KindNever:
		return "never"
	case reflection.KindPromise:
		return "Promise"
	case reflection.KindRegexp:
		return "RegExp"
	case reflection.KindLiteral:
		if reflection.NonDataOf(node, resolve) == reflection.NonDataSymbol {
			return "symbol"
		}
		return cmp.Or(node.TypeName, "value")
	case reflection.KindObjectLiteral, reflection.KindUnion:
		// A callable interface, or a union of functions, symbols or nevers.
		switch reflection.NonDataOf(node, resolve) {
		case reflection.NonDataFunction:
			return "function"
		case reflection.NonDataSymbol:
			return "symbol"
		case reflection.NonDataNever:
			return "never"
		}
		if node.Kind == reflection.KindUnion {
			return cmp.Or(node.TypeName, "union")
		}
		return cmp.Or(node.TypeName, "object")
	case reflection.KindArray:
		return cmp.Or(node.TypeName, "array")
	case reflection.KindTuple:
		return cmp.Or(node.TypeName, "tuple")
	case reflection.KindClass:
		if node.TypeName != "" {
			return node.TypeName
		}
		switch node.SubKind {
		case reflection.SubKindMap:
			return "Map"
		case reflection.SubKindSet:
			return "Set"
		}
		return "class"
	case reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindInfer, reflection.KindRef:
		return cmp.Or(node.TypeName, "value")
	}
	panic("unreachable")
}

// nonDataReason says why a value is dropped: `is a function`, or `holds a symbol` for one deeper inside.
func nonDataReason(node *reflection.RunType, resolve RefResolver) string {
	switch reflection.NonDataOf(node, resolve) {
	case reflection.NonDataFunction:
		return "is a function"
	case reflection.NonDataSymbol:
		return "is a symbol"
	case reflection.NonDataNever:
		return "is `never`"
	case reflection.NonDataOpaque:
		return "has type `" + nonDataTypeLabel(node, resolve) + "`"
	}
	switch reflection.ValueNonData(node, resolve) {
	case reflection.NonDataFunction:
		return "holds a function"
	case reflection.NonDataSymbol:
		return "holds a symbol"
	case reflection.NonDataOpaque:
		return "holds a value with no JSON form"
	}
	return "holds no data"
}

// allSkippedPartsLabel lists what an all-skipped node drops, with reasons: “ `a` is a function, `b` holds a symbol “.
func allSkippedPartsLabel(node *reflection.RunType, resolve RefResolver) string {
	node = resolve(node)
	parts := reflection.AllSkippedParts(node, resolve)
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		switch {
		case node.Kind == reflection.KindUnion:
			labels = append(labels, unionArmLabel(part, resolve))
		case isMethodMember(part.Kind):
			labels = append(labels, "`"+part.Name+"` is a method")
		case part.Kind == reflection.KindIndexSignature:
			labels = append(labels, "`"+indexSignatureText(part, resolve)+"` "+nonDataReason(resolve(part.Child), resolve))
		default:
			labels = append(labels, "`"+part.Name+"` "+nonDataReason(resolve(part.Child), resolve))
		}
	}
	return strings.Join(labels, ", ")
}

// unionArmLabel adds the reason when the arm only holds non-data deeper inside: “ `object` (holds no data) “.
func unionArmLabel(arm *reflection.RunType, resolve RefResolver) string {
	label := "`" + nonDataTypeLabel(arm, resolve) + "`"
	if reflection.NonDataOf(arm, resolve) == reflection.Data {
		label += " (" + nonDataReason(arm, resolve) + ")"
	}
	return label
}

// indexSignatureText names an index signature the way the user wrote it, `[key: string]`.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func indexSignatureText(signature *reflection.RunType, resolve RefResolver) string {
	index := resolve(signature.Index)
	if index == nil {
		return "[key]"
	}
	switch index.Kind {
	case reflection.KindString:
		return "[key: string]"
	case reflection.KindNumber:
		return "[key: number]"
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindUnion, reflection.KindIntersection, reflection.KindArray, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return "[key]"
	}
	panic("unreachable")
}
