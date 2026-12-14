package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Marking a registry entry fixed turns its workaround off: the emitted code takes the typed or plain-JS path again.
func TestProfile_FixedWorkaroundLeavesTheEmit(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	nonData := &reflection.RunType{ID: "nd", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindPropertySignature, Name: "f", IsSafeName: true, Child: makeRef("fn")},
	}}
	mixed := &reflection.RunType{ID: "mix", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")},
	}}
	pos0, pos1 := 0, 1
	optTuple := &reflection.RunType{ID: "ot", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("num")},
	}}
	single := &reflection.RunType{ID: "one", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
	}}
	branded := &reflection.RunType{ID: "br", Kind: reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 3.0}}}
	uniqueSet := &reflection.RunType{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set",
		Arguments:        []*reflection.RunType{{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Child: makeRef("str")}},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"uniqueItems": true}}}
	tagged := func(id, tag, prop, child string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: "k", IsSafeName: true, Child: makeRef(tag)},
			{Kind: reflection.KindPropertySignature, Name: prop, IsSafeName: true, Child: makeRef(child)},
		}}
	}
	union := &reflection.RunType{ID: "un", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("ua"), makeRef("ub")}}
	refs := map[string]*reflection.RunType{"str": str, "num": num, "fn": fn, "nd": nonData, "mix": mixed, "ot": optTuple,
		"one": single, "br": branded, "set": uniqueSet, "un": union, "ua": tagged("ua", "la", "a", "str"), "ub": tagged("ub", "lb", "b", "num"),
		"la": {ID: "la", Kind: reflection.KindLiteral, Literal: "a"}, "lb": {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"}}
	for _, tc := range []struct {
		id         string
		rt         *reflection.RunType
		tag        string
		emitter    Emitter
		typedInput bool
		// workaround is text only the workaround emits.
		workaround func(ts, js string) bool
		// alsoFixed are entries fixed on both sides, so the row's own workaround is reached.
		alsoFixed []string
	}{
		{"optional-rest-tuple-value", optTuple, "rjs", RestoreFromJsonCloneEmitter{}, true, func(ts, _ string) bool { return strings.Contains(ts, ": any") }, nil},
		{"data-only-values", nonData, "ruk", RemoveUnknownKeysEmitter{}, false, func(_, js string) bool { return !strings.Contains(js, "f:v.f") }, nil},
		{"mixed-index-signature-write", mixed, "pjs", PrepareForJsonCloneEmitter{}, false, func(ts, _ string) bool { return !strings.Contains(ts, "const _r: ") }, nil},
		{"slow-constructor-compare", single, "vλs", ValidateStrictEmitter{}, false, func(_, js string) bool { return !strings.Contains(js, "v.constructor === Object") }, nil},
		{"tuple-branded-string-members", branded, "vλl", ValidateEmitter{}, true, func(ts, _ string) bool { return strings.Contains(ts, "(v as string)") }, nil},
		{"typed-unique-items", uniqueSet, "vλl", ValidateEmitter{}, true, func(_, js string) bool { return !strings.Contains(js, "getPureFn(") }, nil},
		{"typed-set-as-unknown", uniqueSet, "vλl", ValidateEmitter{}, true, func(ts, _ string) bool { return strings.Contains(ts, "new Set<unknown>()") }, []string{"typed-unique-items"}},
		{"typed-union-arms", union, "pjs", PrepareForJsonCloneEmitter{}, false, func(ts, _ string) bool { return strings.Contains(ts, "const _o: W_un") }, nil},
	} {
		for _, fixed := range []bool{false, true} {
			walker := newTypedWireTestWalker(tc.rt, tc.tag, tc.emitter, refs)
			walker.FixedTuples = true
			if !tc.typedInput {
				walker.VariantOptions = nil
			}
			walker.Profile = scriptcProfile().WithFixed(tc.alsoFixed...)
			if fixed {
				walker.Profile = walker.Profile.WithFixed(tc.id)
			}
			code, _, _ := walker.Compile()
			code = walker.ContextLines() + code
			if got := tc.workaround(TsText(code), JsText(code)); got == fixed {
				t.Errorf("%s fixed=%v: workaround emitted = %v:\n%s", tc.id, fixed, got, TsText(code))
			}
		}
	}
}

// The same flip for the workarounds the render options and the class lookup read.
func TestProfile_FixedWorkaroundLeavesTheRender(t *testing.T) {
	obj := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
	pos0 := 0
	spread := &reflection.RunType{ID: "sp", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Flags: []string{"rest"}, Child: &reflection.RunType{ID: "str", Kind: reflection.KindString}},
	}}
	for _, tc := range []struct {
		id         string
		workaround func(opts RenderOpts) bool
	}{
		{"stringify-function-tainted-data", func(opts RenderOpts) bool {
			rendered := entrymodules.Graph{}
			rendered.Add(&entrymodules.Entry{Key: operations.PlainHash("prepareForJsonClone") + "_obj1", Kind: entrymodules.KindTypeFn})
			return strings.Contains(compositeEntryWith(t, "jeCL", opts, obj, rendered).ArgsText(), "as (x: unknown) => string")
		}},
		{"typed-decode-delegates", func(opts RenderOpts) bool {
			_, ok := typedDelegateOptions(obj, nil, constants.CacheModules["restoreFromJsonClone"], nil, opts)
			return ok
		}},
		{"spread-tuple-parse-unchecked", func(opts RenderOpts) bool {
			return untypedSpreadWire(opts.Profile, false, spread, nil)
		}},
		{"static-class-handlers", func(opts RenderOpts) bool {
			ctx := &EmitContext{walker: &Walker{Profile: opts.Profile, ClassRegistrations: map[string]ClassRegistration{"cls": {}}}}
			_, ok := ctx.ClassRegistration("cls")
			return ok
		}},
	} {
		for _, fixed := range []bool{false, true} {
			opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
			if fixed {
				opts.Profile = opts.Profile.WithFixed(tc.id)
			}
			if got := tc.workaround(opts); got == fixed {
				t.Errorf("%s fixed=%v: workaround applied = %v", tc.id, fixed, got)
			}
		}
	}
}

// The compact restore gets the typed delegate like the clone one, except on a root undefined it ignores.
func TestTypedDelegateOptions_CompactRestore(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}
	settings := constants.CacheModules["compactFromJson"]
	if _, ok := typedDelegateOptions(&reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}, nil, settings, nil, opts); !ok {
		t.Error("an object root compact restore must take the typed delegate")
	}
	if _, ok := typedDelegateOptions(&reflection.RunType{ID: "und", Kind: reflection.KindUndefined}, nil, settings, nil, opts); ok {
		t.Error("an undefined root compact restore must not take the typed delegate")
	}
}
