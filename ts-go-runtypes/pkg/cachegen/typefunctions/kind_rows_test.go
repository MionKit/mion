package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// everyKind is the input range of every kind switch.
func everyKind() []reflection.ReflectionKind {
	kinds := []reflection.ReflectionKind{reflection.KindRef}
	for kind := reflection.KindNever; kind <= reflection.KindCallSignature; kind++ {
		kinds = append(kinds, kind)
	}
	return kinds
}

// TestIsInlinableLeafValidateKind_EveryKindHasARow: a dropped label panics, a flipped row fails.
func TestIsInlinableLeafValidateKind_EveryKindHasARow(t *testing.T) {
	inlinable := map[reflection.ReflectionKind]bool{
		reflection.KindString: true, reflection.KindNumber: true, reflection.KindBoolean: true,
		reflection.KindBigInt: true, reflection.KindNull: true, reflection.KindUndefined: true,
		reflection.KindVoid: true, reflection.KindRegexp: true, reflection.KindObject: true,
		reflection.KindLiteral: true, reflection.KindEnum: true, reflection.KindPromise: true,
		reflection.KindFunction: true, reflection.KindMethod: true,
		reflection.KindMethodSignature: true, reflection.KindCallSignature: true,
	}
	for _, kind := range everyKind() {
		// A class with no subkind is a user class: it recurses, so it never inlines.
		if got := isInlinableLeafValidateKind(&reflection.RunType{Kind: kind}); got != inlinable[kind] {
			t.Errorf("kind %d: inlinable = %v, want %v", kind, got, inlinable[kind])
		}
	}
}

// TestBaseKindGuard_EveryKindHasARow: a dropped label panics, a guard on a kind with none fails.
func TestBaseKindGuard_EveryKindHasARow(t *testing.T) {
	guarded := map[reflection.ReflectionKind]string{
		reflection.KindString:        "typeof v === 'string'",
		reflection.KindNumber:        numberBaseCheck("", codenode.Argument("v")).Src(),
		reflection.KindBigInt:        "typeof v === 'bigint'",
		reflection.KindClass:         "v instanceof Date && !isNaN(v.getTime())",
		reflection.KindArray:         "Array.isArray(v)",
		reflection.KindTuple:         "Array.isArray(v)",
		reflection.KindObjectLiteral: "typeof v === 'object' && v !== null",
		reflection.KindObject:        "typeof v === 'object' && v !== null",
	}
	for _, kind := range everyKind() {
		if got := baseKindGuard(&reflection.RunType{Kind: kind}, codenode.Argument("v"), "").Src(); got != guarded[kind] {
			t.Errorf("kind %d: guard = %q, want %q", kind, got, guarded[kind])
		}
	}
}

// TestEmitVisitor_UnwalkedKindsKeepTheirAnswer: no family emits code for these kinds, and a dropped label panics.
func TestEmitVisitor_UnwalkedKindsKeepTheirAnswer(t *testing.T) {
	unwalked := []reflection.ReflectionKind{
		reflection.KindParameter, reflection.KindTypeParameter, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindInfer, reflection.KindRef,
	}
	families := []struct {
		name    string
		emitter Emitter
		want    CodeType
	}{
		{"validate", ValidateEmitter{}, CodeNS},
		{"validationErrors", ValidationErrorsEmitter{}, CodeNS},
		{"parse", ParseEmitter{}, CodeNS},
		{"prepareForJson", PrepareForJsonEmitter{}, CodeNS},
		{"prepareForJsonClone", PrepareForJsonCloneEmitter{}, CodeNS},
		{"restoreFromJson", RestoreFromJsonEmitter{}, CodeNS},
		{"restoreFromJsonClone", RestoreFromJsonCloneEmitter{}, CodeNS},
		{"compact", CompactForJsonEmitter{}, CodeNS},
		{"compactRestore", CompactFromJsonEmitter{}, CodeNS},
		{"formatTransform", FormatTransformEmitter{}, CodeS},
		{"removeUnknownKeys", RemoveUnknownKeysEmitter{}, CodeS},
	}
	for _, family := range families {
		for _, kind := range unwalked {
			ctx := &EmitContext{walker: &Walker{}, accessor: codenode.Argument("v")}
			got := family.emitter.EmitVisitor(&reflection.RunType{ID: "n", Kind: kind}, ctx, CodeS)
			if !got.IsEmpty() || got.Type != family.want {
				t.Errorf("%s kind %d: got %+v, want empty code typed %s", family.name, kind, got, family.want)
			}
		}
	}
}
