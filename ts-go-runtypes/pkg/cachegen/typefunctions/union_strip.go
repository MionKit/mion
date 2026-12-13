package typefunctions

import (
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
	if ctx == nil {
		return reflection.NonDataOf(resolved, nil)
	}
	return reflection.NonDataOf(resolved, ctx.ResolveRef)
}

// ctxResolver is ctx's ref resolution, nil without a ctx.
func ctxResolver(ctx *EmitContext) RefResolver {
	if ctx == nil {
		return nil
	}
	return ctx.ResolveRef
}

// valueNonData is reflection.ValueNonData with the walk's own ref resolution.
func valueNonData(resolved *reflection.RunType, ctx *EmitContext) reflection.NonData {
	if ctx == nil {
		return reflection.ValueNonData(resolved, nil)
	}
	return reflection.ValueNonData(resolved, ctx.ResolveRef)
}

// isStrippedUnionMember reports a value no family writes, skipped wherever it can be (reflection.ValueNonData).
// A KeepsNestedNonData family skips only a value that is itself non-data (reflection.NonDataOf).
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
	return []string{label, nonDataReason(resolved, ctxResolver(ctx))}
}

// indexSignatureValueDrop reports whether an index signature's value carries no data, dropped with the family's note.
func indexSignatureValueDrop(signature, resolved *reflection.RunType, ctx *EmitContext) bool {
	if !isStrippedUnionMember(resolved, ctx) {
		return false
	}
	if isCallableValue(resolved, ctx) {
		ctx.EmitDiagnosticSlot(SlotFunctionPropDropped, indexSignatureLabel(signature, ctx))
	} else {
		ctx.EmitDiagnosticSlot(SlotNonSerializablePropDropped, nonDataDropArgs(indexSignatureLabel(signature, ctx), resolved, ctx)...)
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

// indexSignatureLabel names an index signature the way the user wrote it, `[key: string]`.
func indexSignatureLabel(signature *reflection.RunType, ctx *EmitContext) string {
	return indexSignatureText(signature, ctxResolver(ctx))
}

// strippedMemberLabel names a dropped union member for its Warning's {0}, in the user's type vocabulary.
func strippedMemberLabel(resolved *reflection.RunType, ctx *EmitContext) string {
	switch nonDataOf(resolved, ctx) {
	case reflection.NonDataFunction:
		return "function"
	case reflection.NonDataSymbol:
		return "symbol"
	case reflection.NonDataNever:
		return "never"
	case reflection.NonDataOpaque:
		switch resolved.Kind {
		case reflection.KindPromise:
			return "Promise"
		case reflection.KindRegexp:
			return "RegExp"
		}
		if resolved.Name != "" {
			return resolved.Name
		}
		return "non-serializable value"
	}
	if valueNonData(resolved, ctx) == reflection.Data {
		return "value"
	}
	// An arm that only holds non-data, like an object whose every member is dropped.
	return nonDataTypeLabel(resolved, ctxResolver(ctx)) + " (" + nonDataReason(resolved, ctxResolver(ctx)) + ")"
}

// dataOnlyUnionMembers returns the union's member refs with DataOnly-stripped members removed.
// Refs are kept as-is, so the surviving slice keeps a gap-free order that doubles as the `[idx, value]`
// wire index on both encode and decode. Removing every member means the projection is `never`, so the
// ORIGINAL list is returned to preserve the alwaysThrow path (see the file header).
// A genuine drop raises a build-time Warning via SlotUnionMemberDropped, mirroring the property-drop
// warnings (validate-function-property-dropped etc.) so the silent projection is visible. The walker's dedup-by-code collapses it to
// one diagnostic per family per walk; unknown-keys emitters register no code, so the slot is a no-op there.
func dataOnlyUnionMembers(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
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
	droppedLabels := make([]string, 0, strippedCount)
	for _, ref := range children {
		resolved := ctx.ResolveRef(ref)
		if isStrippedUnionMember(resolved, ctx) {
			droppedLabels = append(droppedLabels, strippedMemberLabel(resolved, ctx))
			continue
		}
		survivors = append(survivors, ref)
	}
	ctx.EmitDiagnosticSlot(SlotUnionMemberDropped, strings.Join(droppedLabels, ", "))
	return survivors
}
