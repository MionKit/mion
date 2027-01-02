package typefunctions

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func newTypedWireTestWalker(rt *reflection.RunType, familyTag string, emitter Emitter, refTable map[string]*reflection.RunType) *Walker {
	walker := NewWalker(rt, familyTag+"_"+rt.ID, emitter)
	walker.Typed = true
	walker.FamilyTag = familyTag
	walker.RefTable = refTable
	walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
	return walker
}

// TestTypedWire_KindCoverage pins every ReflectionKind in typedWireRestoreVisitor and typedWireParseVisitor.
func TestTypedWire_KindCoverage(t *testing.T) {
	allKinds := []reflection.ReflectionKind{reflection.KindRef}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		allKinds = append(allKinds, kind)
	}

	restoreExpected := map[reflection.ReflectionKind]CodeType{
		reflection.KindRef:               CodeNS,
		reflection.KindNever:             CodeNS,
		reflection.KindAny:               CodeS,
		reflection.KindUnknown:           CodeS,
		reflection.KindVoid:              CodeE,
		reflection.KindObject:            CodeS,
		reflection.KindString:            CodeS,
		reflection.KindNumber:            CodeS,
		reflection.KindBoolean:           CodeS,
		reflection.KindSymbol:            CodeNS,
		reflection.KindBigInt:            CodeRB,
		reflection.KindNull:              CodeS,
		reflection.KindUndefined:         CodeE,
		reflection.KindRegexp:            CodeNS,
		reflection.KindLiteral:           CodeS,
		reflection.KindTemplateLiteral:   CodeS,
		reflection.KindProperty:          CodeS,
		reflection.KindMethod:            CodeNS,
		reflection.KindFunction:          CodeNS,
		reflection.KindParameter:         CodeNS,
		reflection.KindPromise:           CodeNS,
		reflection.KindClass:             CodeRB,
		reflection.KindTypeParameter:     CodeNS,
		reflection.KindEnum:              CodeS,
		reflection.KindUnion:             CodeS,
		reflection.KindIntersection:      CodeS,
		reflection.KindArray:             CodeS,
		reflection.KindTuple:             CodeS,
		reflection.KindTupleMember:       CodeS,
		reflection.KindEnumMember:        CodeNS,
		reflection.KindRest:              CodeNS,
		reflection.KindObjectLiteral:     CodeRB,
		reflection.KindIndexSignature:    CodeNS,
		reflection.KindPropertySignature: CodeS,
		reflection.KindMethodSignature:   CodeNS,
		reflection.KindInfer:             CodeNS,
		reflection.KindCallSignature:     CodeNS,
	}

	parseExpectedOK := map[reflection.ReflectionKind]bool{
		reflection.KindRef:               false,
		reflection.KindNever:             false,
		reflection.KindAny:               true,
		reflection.KindUnknown:           true,
		reflection.KindVoid:              true,
		reflection.KindObject:            true,
		reflection.KindString:            true,
		reflection.KindNumber:            true,
		reflection.KindBoolean:           true,
		reflection.KindSymbol:            false,
		reflection.KindBigInt:            true,
		reflection.KindNull:              true,
		reflection.KindUndefined:         true,
		reflection.KindRegexp:            false,
		reflection.KindLiteral:           true,
		reflection.KindTemplateLiteral:   true,
		reflection.KindProperty:          true,
		reflection.KindMethod:            false,
		reflection.KindFunction:          false,
		reflection.KindParameter:         false,
		reflection.KindPromise:           false,
		reflection.KindClass:             true,
		reflection.KindTypeParameter:     false,
		reflection.KindEnum:              true,
		reflection.KindUnion:             true,
		reflection.KindIntersection:      true,
		reflection.KindArray:             true,
		reflection.KindTuple:             true,
		reflection.KindTupleMember:       true,
		reflection.KindEnumMember:        false,
		reflection.KindRest:              false,
		reflection.KindObjectLiteral:     true,
		reflection.KindIndexSignature:    true,
		reflection.KindPropertySignature: true,
		reflection.KindMethodSignature:   false,
		reflection.KindInfer:             false,
		reflection.KindCallSignature:     false,
	}

	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	refs := map[string]*reflection.RunType{"str": strRT}
	sampleFor := func(kind reflection.ReflectionKind) *reflection.RunType {
		rt := &reflection.RunType{ID: "sample", Kind: kind}
		switch kind {
		case reflection.KindLiteral:
			rt.Literal = "ok"
		case reflection.KindTemplateLiteral:
			rt.Children = []*reflection.RunType{{Kind: reflection.KindLiteral, Literal: "x"}}
		case reflection.KindEnum:
			rt.Children = []*reflection.RunType{{Kind: reflection.KindEnumMember, Name: "A", Literal: "a"}}
		case reflection.KindArray:
			rt.Child = makeRef("str")
		case reflection.KindTuple:
			rt.Children = []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: makeRef("str")}}
		case reflection.KindUnion:
			rt.Children = []*reflection.RunType{makeRef("str")}
		}
		return rt
	}

	for _, kind := range allKinds {
		wantRestore, okRestore := restoreExpected[kind]
		if !okRestore {
			t.Fatalf("missing restoreExpected row for kind %v", kind)
		}
		wantParse, okParse := parseExpectedOK[kind]
		if !okParse {
			t.Fatalf("missing parseExpectedOK row for kind %v", kind)
		}

		rt := sampleFor(kind)
		restoreWalker := newTypedWireTestWalker(rt, "rjs", RestoreFromJsonCloneEmitter{}, refs)
		restoreWalker.pushStack(rt)
		restoreCtx := restoreWalker.getEmitContext(codenode.Argument("v"))
		gotRestore := typedWireRestoreVisitor(rt, restoreCtx, restoreCtx.Accessor())
		if gotRestore.Type != wantRestore {
			t.Errorf("typedWireRestoreVisitor(%v): got Type=%v (code=%q), want %v", kind, gotRestore.Type, gotRestore.Node.Src(), wantRestore)
		}

		parseWalker := newTypedWireTestWalker(rt, "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
		parseWalker.pushStack(rt)
		parseCtx := parseWalker.getEmitContext(codenode.Argument("v"))
		_, gotParseOK := typedWireParseVisitor(rt, parseCtx, parseCtx.Accessor())
		if gotParseOK != wantParse {
			t.Errorf("typedWireParseVisitor(%v): got ok=%v, want %v", kind, gotParseOK, wantParse)
		}
	}
}

func TestTypedWire_RestoreUndefinedReturnsUndefined(t *testing.T) {
	rt := &reflection.RunType{ID: "undef", Kind: reflection.KindUndefined}
	walker := newTypedWireTestWalker(rt, "rjs", RestoreFromJsonCloneEmitter{}, nil)
	ctx := walker.getEmitContext(codenode.Argument("v"))
	got := typedWireRestoreVisitor(rt, ctx, ctx.Accessor())
	if got.Type != CodeE || got.Node.Src() != "undefined" {
		t.Fatalf("KindUndefined restore: got (%v, %q), want (CodeE, \"undefined\")", got.Type, got.Node.Src())
	}
}

func TestTypedWire_ParseFallbackClearsTypedInputForTupleUnionClass(t *testing.T) {
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	restTuple := &reflection.RunType{
		ID:   "rtup",
		Kind: reflection.KindTuple,
		Children: []*reflection.RunType{
			{Kind: reflection.KindTupleMember, Child: makeRef("str")},
			{Kind: reflection.KindTupleMember, Child: makeRef("dat"), Flags: []string{"rest"}},
		},
	}
	nonScalarUnion := &reflection.RunType{
		ID:       "uni",
		Kind:     reflection.KindUnion,
		Children: []*reflection.RunType{makeRef("dat"), makeRef("str")},
	}
	userClass := &reflection.RunType{
		ID:       "cls",
		Kind:     reflection.KindClass,
		TypeName: "Event",
		ClassRef: &reflection.ClassRef{Name: "Event"},
		Children: []*reflection.RunType{
			{Kind: reflection.KindProperty, Name: "at", IsSafeName: true, Child: makeRef("dat")},
		},
	}
	refs := map[string]*reflection.RunType{
		"dat":  dateRT,
		"str":  strRT,
		"rtup": restTuple,
		"uni":  nonScalarUnion,
		"cls":  userClass,
	}

	for _, tc := range []struct {
		name string
		rt   *reflection.RunType
	}{
		{"restTuple", restTuple},
		{"nonScalarUnion", nonScalarUnion},
		{"userClass", userClass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
			code := compileText(walker).inner.js
			if !strings.Contains(code, "=prs_dat.fn(") && !strings.Contains(code, "=new Date(") {
				t.Errorf("%s: fallback dropped child assignment; got:\n%s", tc.name, code)
			}
			if !walker.TypedInput() {
				t.Errorf("%s: TypedInputOption was not restored after fallback", tc.name)
			}
		})
	}
}

func TestTypedWire_ParseInvalidLabelsMatchParseGo(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	unkRT := &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}
	pMeta := makeProp("pMeta", "meta", "unk", false)
	pCtor := makeProp("pCtor", "constructor", "unk", false)
	refs := map[string]*reflection.RunType{"str": strRT, "unk": unkRT, "pMeta": pMeta, "pCtor": pCtor}
	cases := []struct {
		name string
		rt   *reflection.RunType
		want []string
	}{
		{
			// JSON drops a key holding undefined: a missing required unknown key reads undefined, never inherited.
			name: "requiredUnknownKey",
			rt:   &reflection.RunType{ID: "objUnk", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pMeta"), makeRef("pCtor")}},
			want: []string{"meta:v.meta,", "constructor:Object.prototype.propertyIsEnumerable.call(v,'constructor')?v.constructor:undefined"},
		},
		{
			name: "bigintLiteral",
			rt:   &reflection.RunType{ID: "lbig", Kind: reflection.KindLiteral, Literal: "42", Flags: []string{"bigint"}},
			want: []string{"utl.invalid('literal',"},
		},
		{
			name: "number",
			rt:   &reflection.RunType{ID: "num", Kind: reflection.KindNumber},
			want: []string{"if(!Number.isFinite(v))throw utl.invalid('number',"},
		},
		{
			name: "literal",
			rt:   &reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: "a"},
			want: []string{"utl.invalid('literal',"},
		},
		{
			name: "enum",
			rt:   &reflection.RunType{ID: "enm", Kind: reflection.KindEnum, Values: []any{"A", float64(1)}},
			want: []string{"utl.invalid('enum',"},
		},
		{
			name: "templateLiteral",
			rt: &reflection.RunType{ID: "tpl", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
				"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindNumber)}}}}},
			want: []string{"utl.invalid('templateLiteral',"},
		},
		{
			name: "set",
			rt:   &reflection.RunType{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Children: []*reflection.RunType{makeRef("str")}},
			want: []string{"utl.invalid('array','$',utl.kindOf(v))"},
		},
		{
			name: "map",
			rt:   &reflection.RunType{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Children: []*reflection.RunType{makeRef("str"), makeRef("str")}},
			want: []string{"utl.invalid('array','$',utl.kindOf(v))", "utl.invalid('array','$['+i0+']',utl.kindOf(me0))", "utl.invalid('tuple','$['+i0+']',utl.kindOf(me0))"},
		},
		{
			name: "url",
			rt:   &reflection.RunType{ID: "url", Kind: reflection.KindClass, SubKind: reflection.SubKindUrl},
			want: []string{"if(typeof v!=='string')throw utl.invalid('string','$',utl.kindOf(v));", "new URL("},
		},
		{
			name: "format",
			rt:   &reflection.RunType{ID: "fmt", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"minLength": float64(3)}}},
			want: []string{"utl.invalid('stringFormat',"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
			code := compileText(walker).inner.js
			for _, sub := range tc.want {
				if !strings.Contains(code, sub) {
					t.Errorf("%s: expected %q in:\n%s", tc.name, sub, code)
				}
			}
		})
	}
}

func TestWalker_UseLooseInner(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	unionRT := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str")}}
	indexedObj := &reflection.RunType{
		ID:       "idx",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{{Kind: reflection.KindIndexSignature, Child: makeRef("str")}},
	}
	nonDataObj := &reflection.RunType{
		ID:   "nd",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindProperty, Name: "fn", IsSafeName: true, Child: &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}},
		},
	}
	plainObj := &reflection.RunType{
		ID:       "plain",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{{Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}},
	}
	quotedOptional := &reflection.RunType{
		ID:       "qopt",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{{Kind: reflection.KindPropertySignature, Name: "a-b", Optional: true, Child: makeRef("str")}},
	}
	brandRT := &reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	mixedObj := &reflection.RunType{ID: "mix", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("num")},
		{Kind: reflection.KindIndexSignature, Child: makeRef("str")},
	}}
	sameObj := &reflection.RunType{ID: "same", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Child: makeRef("str")},
	}}
	spreadTuple := &reflection.RunType{ID: "spr", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Child: makeRef("num")},
		{Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: makeRef("str")},
	}}
	overlapping := &reflection.RunType{ID: "ovl", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("num")},
	}}
	refs := map[string]*reflection.RunType{
		"ovl":   overlapping,
		"spr":   spreadTuple,
		"num":   numRT,
		"mix":   mixedObj,
		"same":  sameObj,
		"str":   strRT,
		"uni":   unionRT,
		"idx":   indexedObj,
		"nd":    nonDataObj,
		"plain": plainObj,
		"qopt":  quotedOptional,
	}

	cases := []struct {
		name       string
		rt         *reflection.RunType
		tag        string
		typedInput bool
		want       bool
		fixed      bool
	}{
		{"pjs/plain", plainObj, "pjs", false, false, false},
		{"pjs/union", unionRT, "pjs", false, true, false},
		{"pjs/indexed", indexedObj, "pjs", false, false, false},
		{"ruk/plain", plainObj, "ruk", false, false, false},
		{"ruk/nonData", nonDataObj, "ruk", false, true, false},
		{"ruk/indexed", indexedObj, "ruk", false, true, false},
		{"rjs/typed/plain", plainObj, "rjs", true, false, false},
		{"rjs/typed/union", unionRT, "rjs", true, true, false},
		{"prs/typed/plain", plainObj, "prs", true, false, false},
		{"prs/typed/indexed", indexedObj, "prs", true, false, false},
		{"pjs/quotedOptional", quotedOptional, "pjs", false, false, false},
		{"rjs/typed/quotedOptional", quotedOptional, "rjs", true, false, false},
		{"prst/typed/branded", brandRT, "prst", true, false, false},
		{"pjs/mixedIndexSig", mixedObj, "pjs", false, true, false},
		{"prs/typed/mixedIndexSig", mixedObj, "prs", true, true, false},
		{"pjs/sameIndexSig", sameObj, "pjs", false, false, false},
		{"rjs/typed/overlappingIndexSigs", overlapping, "rjs", true, true, false},
		{"pjs/spreadTuple", spreadTuple, "pjs", false, true, false},
		{"pjs/spreadTuple/fixed", spreadTuple, "pjs", false, false, true},
		{"prs/typed/spreadTuple", spreadTuple, "prs", true, true, false},
		{"prs/typed/spreadTuple/fixed", spreadTuple, "prs", true, true, true},
	}
	emitters := map[string]Emitter{"pjs": PrepareForJsonCloneEmitter{}, "ruk": RemoveUnknownKeysEmitter{}, "rjs": RestoreFromJsonCloneEmitter{},
		"prs": ParseEmitter{}, "prst": ParseEmitter{keyCheck: keyCheckAll}}
	for _, tc := range cases {
		w := &Walker{
			RootType:    tc.rt,
			FamilyTag:   tc.tag,
			options:     emitters[tc.tag].FamilyOptions(),
			RefTable:    refs,
			FixedTuples: tc.fixed,
			Profile:     typedProfile(false),
		}
		if tc.typedInput {
			w.VariantOptions = map[string]bool{constants.TypedInputOption: true}
		}
		if got := w.useLooseInner(); got != tc.want {
			t.Errorf("%s: useLooseInner() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A branded primitive's wire form is its bare primitive: a typed slot gets a TS-only cast to T_<id>, JS stays as is.
func TestTypedWire_BrandedPrimitiveChildCastsToItsType(t *testing.T) {
	brandRT := &reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}}
	arrRT := &reflection.RunType{ID: "arr", Kind: reflection.KindArray, Child: makeRef("brand")}
	objRT := &reflection.RunType{
		ID:   "obj",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("brand")},
			{Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Optional: true, Child: makeRef("brand")},
		},
	}
	refs := map[string]*reflection.RunType{"brand": brandRT, "arr": arrRT, "obj": objRT}
	for _, rt := range []*reflection.RunType{arrRT, objRT} {
		walker := newTypedWireTestWalker(rt, "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
		code := compileText(walker).inner
		if ts := code.ts; !strings.Contains(ts, " as T_brand") {
			t.Errorf("%s: expected a cast to T_brand in:\n%s", rt.ID, ts)
		}
		if js := code.js; strings.Contains(js, "T_brand") {
			t.Errorf("%s: the cast leaked into JS:\n%s", rt.ID, js)
		}
	}
}

// Tuple codecs stay typed over the fixed wire; no `any` local and no loose signature. A decoder of an optional or rest
// tuple stays loose (TestWalker_UseLooseInner): scriptc holds no such value.
func TestTypedWire_TupleShapesStayTyped(t *testing.T) {
	pos0, pos1, pos2 := 0, 1, 2
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	fixedTuple := &reflection.RunType{ID: "ftup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("dat")},
	}}
	shapedTuple := &reflection.RunType{ID: "stup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("dat")},
		{Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("dat")},
	}}
	plainTuple := &reflection.RunType{ID: "ptup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("str")},
	}}
	refs := map[string]*reflection.RunType{"str": strRT, "dat": dateRT, "ftup": fixedTuple, "stup": shapedTuple, "ptup": plainTuple}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
		rt      *reflection.RunType
		want    []string
	}{
		{"rjs", RestoreFromJsonCloneEmitter{}, fixedTuple, []string{"const t0:T_ftup=[el0,ctxFn0(el1)];"}},
		// A slot that cannot hold null takes the batch `null` placeholder, in the signature and in its cast.
		{"pjs", PrepareForJsonCloneEmitter{}, fixedTuple, []string{
			"function pjs_ftup(v:[T_ftup[0]|null,T_ftup[1]|null]):[W_ftup[0]|null,W_ftup[1]|null]{",
			"(v[1]===null?null:(v[1] as Date).toISOString()) as W_dat|null",
		}},
		{"pjs", PrepareForJsonCloneEmitter{}, shapedTuple, []string{
			"(v:[T_stup[0]|null,(T_stup[1]|null)?,...(T_stup[2]|null)[]]):[W_stup[0]|null,W_stup[1]|null,(W_stup[2][number]|null)[]]{",
			"(v.slice(2) as (T_dat|null)[]).map(function(e0:T_dat|null)",
		}},
		{"ruk", RemoveUnknownKeysEmitter{}, plainTuple, []string{"function ruk_ptup(v:T_ptup):T_ptup{return Array.isArray(v)?v.slice() as T_ptup:v}"}},
	} {
		t.Run(tc.tag+"/"+tc.rt.ID, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, tc.tag, tc.emitter, refs)
			walker.FixedTuples = true
			walker.Profile = scriptcProfile()
			if tc.tag == "pjs" || tc.tag == "ruk" {
				walker.VariantOptions = nil
			}
			code := compileText(walker).all()
			ts := code.ts
			for _, sub := range tc.want {
				if !strings.Contains(ts, sub) {
					t.Errorf("expected %q in:\n%s", sub, ts)
				}
			}
			if strings.Contains(ts, ":any") || strings.Contains(ts, "as any") {
				t.Errorf("typed tuple body fell back to any:\n%s", ts)
			}
			if js := code.js; strings.Contains(js, "T_") || strings.Contains(js, "W_") {
				t.Errorf("a type leaked into JS:\n%s", js)
			}
		})
	}
}

// String and number keyed records copy through a typed literal; a number key reads `+k` in TS only.
func TestTypedWire_RecordShapesStayTyped(t *testing.T) {
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	mixed := &reflection.RunType{ID: "mix", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("dat")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("dat")},
	}}
	byNumber := &reflection.RunType{ID: "byn", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("dat")},
	}}
	strRec := &reflection.RunType{ID: "srec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")},
	}}
	refs := map[string]*reflection.RunType{"str": {ID: "str", Kind: reflection.KindString}, "num": numRT, "dat": dateRT, "mix": mixed, "byn": byNumber, "srec": strRec}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
		rt      *reflection.RunType
		ts, js  []string
	}{
		{"pjs", PrepareForJsonCloneEmitter{}, mixed, []string{"const _r:W_mix={a:v.a.toISOString()};", "_r[k0]=(v[k0] as Date).toISOString()"}, []string{"_r[k0]=v[k0].toISOString()"}},
		{"pjs", PrepareForJsonCloneEmitter{}, byNumber, []string{"_r[k0 as `${number}`]=(v[k0 as `${number}`] as Date).toISOString()"}, []string{"_r[k0]=v[k0].toISOString()"}},
		{"ruk", RemoveUnknownKeysEmitter{}, strRec, []string{"||Object.prototype.toString.call(v)!=='[object Object]')", "return v;const _r:T_srec={a:v.a};", "_r[k0]=v[k0]!}"}, []string{"const _r={a:v.a};", "_r[k0]=v[k0]}"}},
		{"rjs", RestoreFromJsonCloneEmitter{}, mixed, []string{"const r0:T_mix={a:ctxFn0(v)};", "function(el0:W_dat,k0:string)", "const el0=v[k0]!;r0[k0]=ctxFn1(el0,k0)"}, nil},
		{"prs", ParseEmitter{strategy: parseStrategyClone}, byNumber, []string{"const r0:T_byn={};", "const el0=v[k0 as `${number}`]!;", "r0[k0 as `${number}`]=d0;"}, []string{"const el0=v[k0];", "r0[k0]=d0;"}},
	} {
		t.Run(tc.tag+"/"+tc.rt.ID, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, tc.tag, tc.emitter, refs)
			walker.FixedTuples = true
			walker.Profile = scriptcProfile()
			if tc.tag == "pjs" || tc.tag == "ruk" {
				walker.VariantOptions = nil
			}
			code := compileText(walker).all()
			ts, js := code.ts, code.js
			for _, sub := range tc.ts {
				if !strings.Contains(ts, sub) {
					t.Errorf("expected %q in TS:\n%s", sub, ts)
				}
			}
			for _, sub := range tc.js {
				if !strings.Contains(js, sub) {
					t.Errorf("expected %q in JS:\n%s", sub, js)
				}
			}
			if strings.Contains(ts, ":any") || strings.Contains(ts, "as any") {
				t.Errorf("typed record body fell back to any:\n%s", ts)
			}
		})
	}
}

// Under scriptc a ruk copy of a Map and an optional member stays typed; the JS is unchanged.
func TestTypedWire_RukMapAndOptionalStayTyped(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	inner := &reflection.RunType{ID: "inr", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
	}}
	mapRT := &reflection.RunType{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{
		{Kind: reflection.KindParameter, Child: makeRef("str")}, {Kind: reflection.KindParameter, Child: makeRef("inr")},
	}}
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "m", IsSafeName: true, Child: makeRef("map")},
		{Kind: reflection.KindPropertySignature, Name: "opt", IsSafeName: true, Optional: true, Child: makeRef("inr")},
	}}
	refs := map[string]*reflection.RunType{"str": str, "inr": inner, "map": mapRT, "root": root}
	for _, tc := range []struct {
		rt     *reflection.RunType
		ts, js []string
	}{
		{mapRT, []string{"new Map<T_str,T_inr>();", "e0:[T_str,T_inr]"}, []string{"new Map();"}},
		{root, []string{"v.opt!.a"}, []string{"v.opt.a"}},
	} {
		t.Run(tc.rt.ID, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, "ruk", RemoveUnknownKeysEmitter{}, refs)
			walker.Profile = scriptcProfile()
			walker.VariantOptions = nil
			code := compileText(walker).all()
			ts, js := code.ts, code.js
			for _, sub := range tc.ts {
				if !strings.Contains(ts, sub) {
					t.Errorf("expected %q in TS:\n%s", sub, ts)
				}
			}
			for _, sub := range tc.js {
				if !strings.Contains(js, sub) {
					t.Errorf("expected %q in JS:\n%s", sub, js)
				}
			}
			if strings.Contains(ts, ":any") {
				t.Errorf("ruk body fell back to any:\n%s", ts)
			}
		})
	}
}

// A branded primitive root decodes to its T_<id> in TS only, never through the loose any body.
func TestTypedWire_BrandedRootStaysTyped(t *testing.T) {
	meta := []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}
	strBrand := &reflection.RunType{ID: "sb", Kind: reflection.KindString, TypeMeta: meta}
	bigBrand := &reflection.RunType{ID: "bb", Kind: reflection.KindBigInt, TypeMeta: meta}
	refs := map[string]*reflection.RunType{"sb": strBrand, "bb": bigBrand}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
		rt      *reflection.RunType
		ts, js  string
	}{
		{"prs", ParseEmitter{strategy: parseStrategyClone}, strBrand, "return v as T_sb}", "return v}"},
		{"rjs", RestoreFromJsonCloneEmitter{}, bigBrand, " as T_bb", "BigInt("},
	} {
		t.Run(tc.tag+"/"+tc.rt.ID, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, tc.tag, tc.emitter, refs)
			code := compileText(walker).all()
			ts, js := code.ts, code.js
			if !strings.Contains(ts, tc.ts) || strings.Contains(ts, ":any") {
				t.Errorf("expected %q and no any in TS:\n%s", tc.ts, ts)
			}
			if !strings.Contains(js, tc.js) || strings.Contains(js, "T_") {
				t.Errorf("expected %q and no T_ in JS:\n%s", tc.js, js)
			}
		})
	}
}

// Under scriptc a user class never goes loose: ruk copies it through its typed handler or to a plain T_<id>,
// and a parse of a class with its own serializer reads it through the handler, then validates the instance.
func TestTypedWire_UserClassStaysTyped(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	class := func(id string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: reflection.SubKindNone, TypeName: "Pt" + id, Children: []*reflection.RunType{
			{Kind: reflection.KindProperty, Name: "px", IsSafeName: true, Child: makeRef("num")},
		}}
	}
	plain, reg, ser := class("pl"), class("rg"), class("sr")
	refs := map[string]*reflection.RunType{"num": num, "pl": plain, "rg": reg, "sr": ser}
	registrations := map[string]ClassRegistration{"rg": {}, "sr": {HasSerialize: true, HasDeserialize: true}}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
		rt      *reflection.RunType
		want    string
	}{
		{"ruk", RemoveUnknownKeysEmitter{}, plain, "return {px:v.px}"},
		{"ruk", RemoveUnknownKeysEmitter{}, reg, "return __rtcs_rg.des(ctxFn0(v))"},
		{"ruk", RemoveUnknownKeysEmitter{}, ser, "return __rtcs_sr.des(__rtcs_sr.ser(v))"},
		{"prs", ParseEmitter{strategy: parseStrategyClone}, ser, "const c0=__rtcs_sr.des(v);if(!("},
	} {
		t.Run(tc.tag+"/"+tc.rt.ID, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, tc.tag, tc.emitter, refs)
			walker.Profile = scriptcProfile()
			walker.ClassRegistrations = registrations
			if tc.tag == "ruk" {
				walker.VariantOptions = nil
			}
			compiled := compileText(walker)
			ts := compiled.all().ts
			if !strings.Contains(compiled.inner.js, tc.want) || strings.Contains(ts, ":any") || strings.Contains(ts, "Object.create") {
				t.Errorf("expected %q, no any, no Object.create:\n%s", tc.want, ts)
			}
		})
	}
}

// A plain parse or restore root of a registered scriptc class returns the handler's instance, not v.
func TestTypedWire_ScriptcRegisteredClassRootReturnsTheInstance(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	reg := &reflection.RunType{ID: "rg", Kind: reflection.KindClass, SubKind: reflection.SubKindNone, TypeName: "Ptrg", Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "px", IsSafeName: true, Child: makeRef("num")},
		{Kind: reflection.KindProperty, Name: "pb", IsSafeName: true, Child: makeRef("big")},
	}}
	registrations := map[string]ClassRegistration{"rg": {}, "sr": {HasSerialize: true, HasDeserialize: true}}
	for _, tc := range []struct {
		tag, classID, want string
		emitter            Emitter
	}{
		{"prs", "rg", "el1=BigInt(el1);const r0={px:el0,pb:el1};v=r0;return __rtcs_rg.des(v)}", ParseEmitter{strategy: parseStrategyClone}},
		{"rjs", "rg", "p1=typeof p1==='string'&&reBigWire.test(p1)?BigInt(p1):p1;const r0={px:v.px,pb:p1};v=r0}return __rtcs_rg.des(v)}", RestoreFromJsonCloneEmitter{}},
		{"rjs", "sr", "(v){return __rtcs_sr.des(v)}", RestoreFromJsonCloneEmitter{}},
	} {
		t.Run(tc.tag+"/"+tc.classID, func(t *testing.T) {
			class := *reg
			class.ID = tc.classID
			walker := newTypedWireTestWalker(&class, tc.tag, tc.emitter, map[string]*reflection.RunType{"num": num, "big": big, tc.classID: &class})
			walker.VariantOptions = nil
			walker.Profile = scriptcProfile()
			walker.ClassRegistrations = registrations
			code := compileText(walker).inner
			if js := code.js; !strings.HasSuffix(js, tc.want) {
				t.Errorf("expected the handler's instance returned, ending %q:\n%s", tc.want, js)
			}
		})
	}
}

// Under scriptc a pjs union with one object member, or a discriminant, encodes each member through its own type;
// without a discriminant it keeps the loose merged body. Plain JS never changes.
func TestTypedWire_UnionEncodeStaysTyped(t *testing.T) {
	prop := func(name, ref string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(ref)}
	}
	obj := func(id string, props ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: props}
	}
	refs := map[string]*reflection.RunType{
		"str": {ID: "str", Kind: reflection.KindString},
		"num": {ID: "num", Kind: reflection.KindNumber},
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		"la":  {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":  {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
	}
	refs["ma"] = obj("ma", prop("k", "la", false), prop("x", "dat", true))
	refs["mb"] = obj("mb", prop("k", "lb", false), prop("n", "num", false))
	refs["pa"] = obj("pa", prop("d", "dat", false))
	refs["pb"] = obj("pb", prop("d", "dat", false), prop("n", "num", false))
	// A named class may write any JSON kind, so beside it the object is the `[-1, …]` pair.
	refs["usr"] = &reflection.RunType{ID: "usr", Kind: reflection.KindClass, TypeName: "User", Children: []*reflection.RunType{prop("u", "str", false)}}
	union := func(id string, members ...string) *reflection.RunType {
		union := &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, m := range members {
			union.Children = append(union.Children, makeRef(m))
		}
		refs[id] = union
		return union
	}
	disc, single, plain := union("ud", "ma", "mb"), union("us", "usr", "pa"), union("un", "pa", "pb")
	for _, tc := range []struct {
		rt           *reflection.RunType
		loose        bool
		want, wantJS string
	}{
		{disc, false, "const _o:W_ud={k:(v as T_ma).k};if((v as T_ma).x!==undefined)_o.x=((v as T_ma).x as Date).toISOString();return _o}", "const _o={k:v.k,n:v.n};return _o}"},
		{single, false, "const _o:Extract<W_us,[-1,unknown]>[1]={d:(v as T_pa).d.toISOString()};return [-1,_o] as W_us}", "const _o={d:v.d.toISOString()};return [-1,_o]}"},
		{plain, true, "(v as any).d.toISOString()", "{d:v.d.toISOString()}"},
	} {
		t.Run(tc.rt.ID, func(t *testing.T) {
			walker := newTypedWireTestWalker(tc.rt, "pjs", PrepareForJsonCloneEmitter{}, refs)
			walker.VariantOptions = nil
			walker.Profile = scriptcProfile()
			if got := walker.useLooseInner(); got != tc.loose {
				t.Fatalf("useLooseInner = %v, want %v", got, tc.loose)
			}
			code := compileText(walker).all()
			if ts := code.ts; !strings.Contains(ts, tc.want) {
				t.Errorf("expected %q in TS:\n%s", tc.want, ts)
			}
			if js := code.js; !strings.Contains(js, tc.wantJS) || strings.Contains(js, "T_") {
				t.Errorf("expected %q and no T_ in JS:\n%s", tc.wantJS, js)
			}
		})
	}
}

// Under scriptc a typed-input union decodes member by member, with no `any`.
func TestTypedWire_UnionDecodeStaysTyped(t *testing.T) {
	prop := func(name, ref string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"str": {ID: "str", Kind: reflection.KindString},
		"num": {ID: "num", Kind: reflection.KindNumber},
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		"la":  {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":  {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
	}
	refs["ma"] = &reflection.RunType{ID: "ma", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("k", "la", false), prop("x", "dat", false)}}
	refs["mb"] = &reflection.RunType{ID: "mb", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("k", "lb", false), prop("n", "num", false)}}
	refs["ud"] = &reflection.RunType{ID: "ud", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("ma"), makeRef("mb")}}
	// A named class may write any JSON kind: beside a string both are pairs.
	refs["usr"] = &reflection.RunType{ID: "usr", Kind: reflection.KindClass, TypeName: "User", Children: []*reflection.RunType{prop("u", "num", false)}}
	refs["uc"] = &reflection.RunType{ID: "uc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("usr"), makeRef("str")}}
	// `node` is called through its own function, so the pair's object travels as a hoisted param.
	refs["node"] = &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{prop("d", "dat", false), prop("next", "node", true)}}
	refs["holds"] = &reflection.RunType{ID: "holds", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("node", "node", false)}}
	refs["up"] = &reflection.RunType{ID: "up", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("usr"), makeRef("str"), makeRef("holds")}}
	for _, tc := range []struct {
		union   string
		tag     string
		emitter Emitter
		want    []string
	}{
		{"ud", "prs", ParseEmitter{strategy: parseStrategyClone}, []string{
			"let ur0:T_ud;ul0:{if(typeof v==='string'){ur0=v;break ul0}",
			"if(typeof v==='object'&&v!==null&&!Array.isArray(v)){",
			"const obj0:Exclude<W_ud,string|number|boolean|null>=v;if(obj0.k==='a'){const om0:W_ma=obj0;",
			"ur0=r0;break ul0}",
		}},
		{"ud", "rjs", RestoreFromJsonCloneEmitter{}, []string{
			"if(typeof v==='string')return v;",
			"const ctxFn0=function(om0:W_ma){",
			"if(obj0.k==='a'){const om0:W_ma=obj0;",
			"const r0:T_ma={k:om0.k,x:ctxFn0(om0)};return r0",
			"utl.invalid('string','$.x',",
		}},
		{"uc", "prs", ParseEmitter{strategy: parseStrategyClone}, []string{
			"if(!Array.isArray(v))throw utl.invalid('union','$',utl.kindOf(v));const idx0=v[0];if(idx0===0){if(v.length!==2)throw utl.invalid('union','$',utl.kindOf(v));",
			"if(idx0===1){if(v.length!==2)throw utl.invalid('union','$',utl.kindOf(v));const el1=v[1];if(typeof el1!=='string')",
		}},
		{"up", "prs", ParseEmitter{strategy: parseStrategyClone}, []string{
			"function(obj0:Extract<W_up,[-1,unknown]>[1]){", "const r0:T_holds={node:ctxFn1(obj0)};",
		}},
		{"uc", "rjs", RestoreFromJsonCloneEmitter{}, []string{
			"if(!Array.isArray(v))throw utl.invalid('union','$',utl.kindOf(v));const idx0=v[0];if(idx0===0){if(v.length!==2)throw utl.invalid('union','$',utl.kindOf(v));",
			"if(idx0===1){if(v.length!==2)throw utl.invalid('union','$',utl.kindOf(v));const el1=v[1];return el1}",
		}},
	} {
		t.Run(tc.union+"/"+tc.tag, func(t *testing.T) {
			walker := newTypedWireTestWalker(refs[tc.union], tc.tag, tc.emitter, refs)
			walker.Profile = scriptcProfile()
			if walker.useLooseInner() {
				t.Fatal("a discriminated union went loose")
			}
			code := compileText(walker).all()
			ts := code.ts
			for _, want := range tc.want {
				if !strings.Contains(ts, want) {
					t.Errorf("expected %q in TS:\n%s", want, ts)
				}
			}
			if strings.Contains(ts, ":any") {
				t.Errorf("unexpected any in TS:\n%s", ts)
			}
		})
	}
}

// scriptc's data-only T_<id> has no function or symbol member, so its ruk copy drops one plain JS shares by reference.
func TestTypedWire_RukDropsNonDataMemberUnderScriptc(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindPropertySignature, Name: "f", IsSafeName: true, Child: makeRef("fn")},
		{Kind: reflection.KindPropertySignature, Name: "s", IsSafeName: true, Child: makeRef("sym")},
	}}
	refs := map[string]*reflection.RunType{"str": str, "fn": fn, "sym": {ID: "sym", Kind: reflection.KindSymbol}, "root": root}
	for _, scriptc := range []bool{false, true} {
		walker := newTypedWireTestWalker(root, "ruk", RemoveUnknownKeysEmitter{}, refs)
		walker.Profile = typedProfile(scriptc)
		walker.VariantOptions = nil
		code := compileText(walker).inner
		for _, share := range []string{"f:v.f", "s:v.s"} {
			if got := strings.Contains(code.js, share); got == scriptc {
				t.Errorf("scriptc=%v: %s = %v, want %v:\n%s", scriptc, share, got, !scriptc, code.js)
			}
		}
	}
}

// A mixed index signature writes into an untyped target; a template-keyed one into W_/T_, which read its key as string.
func TestTypedWire_LooseIndexSigBuildsUntypedTarget(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	tpl := &reflection.RunType{ID: "tpl", Kind: reflection.KindTemplateLiteral}
	mixed := &reflection.RunType{ID: "mix", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")},
	}}
	templated := &reflection.RunType{ID: "tk", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("tpl"), Child: makeRef("num")},
	}}
	refs := map[string]*reflection.RunType{"str": str, "num": num, "tpl": tpl, "mix": mixed, "tk": templated}
	for _, rt := range []*reflection.RunType{mixed, templated} {
		for _, tc := range []struct {
			tag     string
			emitter Emitter
		}{{"pjs", PrepareForJsonCloneEmitter{}}, {"rjs", RestoreFromJsonCloneEmitter{}}} {
			walker := newTypedWireTestWalker(rt, tc.tag, tc.emitter, refs)
			walker.FixedTuples = true
			walker.Profile = scriptcProfile()
			if tc.tag == "pjs" {
				walker.VariantOptions = nil
			}
			code := compileText(walker).all()
			ts := code.ts
			typed := strings.Contains(ts, "const _r:W_") || strings.Contains(ts, "const r0:T_")
			if typed != (rt == templated) || (rt == templated && strings.Contains(ts, ":any")) {
				t.Errorf("%s/%s: keyed-write target typed = %v:\n%s", tc.tag, rt.ID, typed, ts)
			}
		}
	}
}

// A decoded optional or rest tuple is never cast to its type: scriptc holds no value of it (SC2001).
func TestTypedWire_OptionalRestTupleDecodesUntyped(t *testing.T) {
	pos0, pos1, pos2 := 0, 1, 2
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	tuple := &reflection.RunType{ID: "stup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("dat")},
		{Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("dat")},
	}}
	restOnly := &reflection.RunType{ID: "rtup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{Kind: reflection.KindTupleMember, Position: &pos1, Flags: []string{"rest"}, Child: makeRef("dat")},
	}}
	holder := &reflection.RunType{ID: "hold", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "rest", IsSafeName: true, Child: makeRef("rtup")},
	}}
	refs := map[string]*reflection.RunType{"str": {ID: "str", Kind: reflection.KindString}, "dat": dateRT, "stup": tuple, "rtup": restOnly, "hold": holder}
	for _, rt := range []*reflection.RunType{tuple, restOnly, holder} {
		for _, typedInput := range []bool{false, true} {
			walker := newTypedWireTestWalker(rt, "rjs", RestoreFromJsonCloneEmitter{}, refs)
			walker.FixedTuples = true
			walker.Profile = scriptcProfile()
			if !typedInput {
				walker.VariantOptions = nil
			}
			code := compileText(walker).all()
			ts := code.ts
			if strings.Contains(ts, "as T_"+rt.ID) || strings.Contains(ts, ":T_rtup=") || strings.Contains(ts, ":T_stup=") {
				t.Errorf("%s typedInput=%v: decoded tuple is typed:\n%s", rt.ID, typedInput, ts)
			}
			if typedInput && !strings.Contains(ts, "const t0:any=[") {
				t.Errorf("%s: the rebuilt tuple writes no `any`:\n%s", rt.ID, ts)
			}
		}
	}
}

// A hoisted ruk child loses TS narrowing: an optional tuple slot and a symbol-keyed value are read with a TS-only `!`.
func TestTypedWire_RukHoistedReadsAssertPresent(t *testing.T) {
	pos0 := 0
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	sym := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	inner := &reflection.RunType{ID: "in", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
	}}
	optTuple := &reflection.RunType{ID: "ot", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &pos0, Optional: true, Child: makeRef("in")},
	}}
	symRec := &reflection.RunType{ID: "sr", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("sym"), Child: makeRef("in")},
	}}
	refs := map[string]*reflection.RunType{"str": str, "sym": sym, "in": inner, "ot": optTuple, "sr": symRec}
	for _, tc := range []struct {
		rt     *reflection.RunType
		ts, js string
	}{
		{optTuple, "{a:v[0]!.a}", "{a:v[0].a}"},
		{symRec, "v[s0]!", "v[s0]"},
	} {
		walker := newTypedWireTestWalker(tc.rt, "ruk", RemoveUnknownKeysEmitter{}, refs)
		walker.FixedTuples = true
		walker.Profile = scriptcProfile()
		walker.VariantOptions = nil
		code := compileText(walker).all()
		if ts := code.ts; !strings.Contains(ts, tc.ts) {
			t.Errorf("%s: expected %q in TS:\n%s", tc.rt.ID, tc.ts, ts)
		}
		if js := code.js; !strings.Contains(js, tc.js) {
			t.Errorf("%s: expected %q in JS:\n%s", tc.rt.ID, tc.js, js)
		}
	}
}

// Scriptc's typed record has no slot for an unadmitted key; dropping it would pass validation plain JS refuses.
func TestTypedWire_UnmatchedRecordKeyThrowsUnderScriptc(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	record := &reflection.RunType{ID: "trec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("dat")},
	}}
	refs := map[string]*reflection.RunType{"num": num, "dat": dateRT, "trec": record}
	for _, scriptc := range []bool{false, true} {
		walker := newTypedWireTestWalker(record, "rjs", RestoreFromJsonCloneEmitter{}, refs)
		walker.FixedTuples = true
		walker.Profile = typedProfile(scriptc)
		code := compileText(walker).all()
		js := code.js
		if got := strings.Contains(js, "throw utl.invalid('never'"); got != scriptc {
			t.Errorf("scriptc=%v: throws = %v, want %v:\n%s", scriptc, got, scriptc, js)
		}
		if got := strings.Contains(js, "]="+"v["); got == scriptc {
			t.Errorf("scriptc=%v: raw key copy = %v, want %v:\n%s", scriptc, got, !scriptc, js)
		}
	}
}

// A scalar union with a member read back differently: `string | undefined` writes undefined as a bare `null`, so the
// typed parse reads it by its JSON kind; `null | undefined` both write `null`, so both members are pairs.
func TestTypedWire_ScalarUnionParsesBareOrPair(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"str": {ID: "str", Kind: reflection.KindString},
		"nul": {ID: "nul", Kind: reflection.KindNull},
		"und": {ID: "und", Kind: reflection.KindUndefined},
	}
	refs["su"] = &reflection.RunType{ID: "su", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("und"), makeRef("str")}}
	refs["nu"] = &reflection.RunType{ID: "nu", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("nul"), makeRef("und")}}
	for _, row := range []struct {
		union  string
		paired bool
	}{{"su", false}, {"nu", true}} {
		layout := wireUnionOf(refs[row.union], &EmitContext{walker: &Walker{RefTable: refs}}, wireKeyed)
		if layout.NeedsDiscriminator != row.paired {
			t.Fatalf("%s: the encoder pairs = %v, want %v", row.union, layout.NeedsDiscriminator, row.paired)
		}
		walker := newTypedWireTestWalker(refs[row.union], "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
		walker.Profile = scriptcProfile()
		code := compileText(walker).all()
		ts := code.ts
		if strings.Contains(ts, "idx0===") != row.paired || strings.Contains(ts, "v===null") == row.paired {
			t.Errorf("%s: the typed parse reads the wrong wire, pair expected = %v:\n%s", row.union, row.paired, ts)
		}
	}
}

// A compact walk merges a union's object members into one array, so a nested object union keeps the
// compact encoder and the typed compact decoder loose. The clone encoder is not affected.
func TestTypedWire_CompactObjectUnionStaysLoose(t *testing.T) {
	prop := func(name, ref string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"num": {ID: "num", Kind: reflection.KindNumber},
		"str": {ID: "str", Kind: reflection.KindString},
	}
	refs["pa"] = &reflection.RunType{ID: "pa", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("n", "num")}}
	refs["pb"] = &reflection.RunType{ID: "pb", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("s", "str")}}
	refs["un"] = &reflection.RunType{ID: "un", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("pa"), makeRef("pb")}}
	refs["box"] = &reflection.RunType{ID: "box", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("u", "un")}}
	for _, tc := range []struct {
		tag   string
		loose bool
	}{{"cj", true}, {"cjr", true}, {"pjs", false}} {
		t.Run(tc.tag, func(t *testing.T) {
			walker := newTypedWireTestWalker(refs["box"], tc.tag, PrepareForJsonCloneEmitter{}, refs)
			walker.Profile = scriptcProfile()
			if got := walker.useLooseInner(); got != tc.loose {
				t.Fatalf("useLooseInner = %v, want %v", got, tc.loose)
			}
		})
	}
}

// A Date member passes the object guard, so a member arm rules it out before reading the discriminant: TS refuses
// `v.kind` on `Date | {kind}`. Only when such a member is there.
func TestTypedWire_UnionDiscRulesOutDateMember(t *testing.T) {
	prop := func(name, ref string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"num": {ID: "num", Kind: reflection.KindNumber},
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
		"la":  {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":  {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
	}
	refs["ma"] = &reflection.RunType{ID: "ma", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("kind", "la"), prop("n", "num")}}
	refs["mb"] = &reflection.RunType{ID: "mb", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("kind", "lb"), prop("n", "num")}}
	refs["ud"] = &reflection.RunType{ID: "ud", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("ma"), makeRef("mb")}}
	refs["ue"] = &reflection.RunType{ID: "ue", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("dat"), makeRef("ma"), makeRef("mb")}}
	for id, want := range map[string]string{"ue": "!(v instanceof Date)&&v.kind==='a'", "ud": "v!==null&&v.kind==='a'"} {
		walker := newTypedWireTestWalker(refs[id], "pjs", PrepareForJsonCloneEmitter{}, refs)
		walker.Profile = scriptcProfile()
		code := compileText(walker).all()
		if ts := code.ts; !strings.Contains(ts, want) {
			t.Errorf("%s: expected the guard to read %q:\n%s", id, want, ts)
		}
	}
}

// The undefined arm of an enveloped union writes the `null` JSON holds, never `v`, so no cast is needed.
func TestTypedWire_UnionUndefinedArmWritesNull(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"und": {ID: "und", Kind: reflection.KindUndefined},
		"nul": {ID: "nul", Kind: reflection.KindNull},
		"str": {ID: "str", Kind: reflection.KindString},
	}
	refs["u"] = &reflection.RunType{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("und"), makeRef("nul"), makeRef("str")}}
	walker := newTypedWireTestWalker(refs["u"], "pjs", PrepareForJsonCloneEmitter{}, refs)
	walker.Profile = scriptcProfile()
	code := compileText(walker).all()
	if ts := code.ts; !strings.Contains(ts, "return [0,null] as W_u") {
		t.Errorf("expected the undefined arm to write null:\n%s", ts)
	}
	if js := code.js; !strings.Contains(js, "return [0,null];") {
		t.Errorf("expected the plain JS undefined arm to write null:\n%s", js)
	}
}

// The undefined arm of a tagged union restores as undefined without its payload; parse checks that it is `null`.
func TestTypedWire_UnionUndefinedArmReadsItsPayloadInParseOnly(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"und": {ID: "und", Kind: reflection.KindUndefined},
		"nul": {ID: "nul", Kind: reflection.KindNull},
		"str": {ID: "str", Kind: reflection.KindString},
	}
	refs["u"] = &reflection.RunType{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("und"), makeRef("nul"), makeRef("str")}}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
		want    string
	}{
		{"rjs", RestoreFromJsonCloneEmitter{}, "if(idx0===0){if(v.length!==2)throw utl.invalid('union','$',utl.kindOf(v));return undefined}"},
		{"prs", ParseEmitter{strategy: parseStrategyClone}, "if(idx0===0){if(v.length!==2)throw utl.invalid('union','$',utl.kindOf(v));const el0=v[1];if(el0!==undefined&&el0!==null)throw utl.invalid('undefined','$[1]',utl.kindOf(el0));ur0=undefined;break ul0}"},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			walker := newTypedWireTestWalker(refs["u"], tc.tag, tc.emitter, refs)
			walker.Profile = scriptcProfile()
			code := compileText(walker).all()
			if ts := code.ts; !strings.Contains(ts, tc.want) {
				t.Errorf("expected %q in TS:\n%s", tc.want, ts)
			}
		})
	}
}

// The wire type keeps the `undefined` key, so its check is typed; TypeScript infers `any` for a `new Set()` of `never`.
func TestTypedWire_ParseOfUndefinedKeysAndNeverItems(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"str":   {ID: "str", Kind: reflection.KindString},
		"und":   {ID: "und", Kind: reflection.KindUndefined},
		"nev":   {ID: "nev", Kind: reflection.KindNever},
		"und_p": {ID: "und_p", Kind: reflection.KindPropertySignature, Name: "gone", IsSafeName: true, Child: makeRef("und")},
		"rec":   {ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")}},
		"idx":   {ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("und")},
		"str_p": {ID: "str_p", Kind: reflection.KindPropertySignature, Name: "b", IsSafeName: true, Child: makeRef("str")},
		"obj":   {ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("und_p"), makeRef("str_p")}},
		"list":  {ID: "list", Kind: reflection.KindArray, Child: makeRef("nev")},
		"set":   {ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{makeRef("item")}},
		"item":  {ID: "item", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Child: makeRef("nev")},
	}
	for id, want := range map[string]string{
		"obj":  "if(v.gone!==undefined)throw utl.invalid('undefined','$.gone',",
		"und":  "!(Array.isArray(v)&&(v as unknown as unknown[]).length===1&&",
		"rec":  "const el0=v[k0] as W_und;if(el0!==undefined)throw utl.invalid('undefined','$.'+k0,",
		"list": "if(v.length!==0)throw utl.invalid('never','$[0]',utl.kindOf(v[0]));return []",
		"set":  "=new Set<T_nev>()",
	} {
		t.Run(id, func(t *testing.T) {
			walker := newTypedWireTestWalker(refs[id], "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
			walker.Profile = scriptcProfile()
			if ts := compileText(walker).all().ts; !strings.Contains(ts, want) {
				t.Errorf("expected %q in TS:\n%s", want, ts)
			}
		})
	}
}

// A restore fills a fresh array, so a readonly target types it as a mutable array of its items.
func TestTypedWire_ReadonlyArrayRestoreFillsAMutableArray(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
	}
	refs["ra"] = &reflection.RunType{ID: "ra", Kind: reflection.KindArray, Readonly: true, Child: makeRef("dat")}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
	}{
		{"rjs", RestoreFromJsonCloneEmitter{}},
		{"prs", ParseEmitter{strategy: parseStrategyClone}},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			walker := newTypedWireTestWalker(refs["ra"], tc.tag, tc.emitter, refs)
			walker.Profile = scriptcProfile()
			code := compileText(walker).all()
			if ts := code.ts; !strings.Contains(ts, ":T_ra[number][]=new Array(") {
				t.Errorf("expected a mutable array target in TS:\n%s", ts)
			}
		})
	}
}

// A rebuilt record is written key by key, which TS refuses on a readonly index signature. A writable one keeps its type.
func TestTypedWire_ReadonlyRecordCopyFillsAWritableRecord(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"str": {ID: "str", Kind: reflection.KindString},
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
	}
	for id, readonly := range map[string]bool{"wr": false, "ro": true} {
		refs[id+"Sig"] = &reflection.RunType{ID: id + "Sig", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("dat"), Readonly: readonly}
		refs[id] = &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef(id + "Sig")}}
	}
	for tag, emitter := range map[string]Emitter{
		"rjs": RestoreFromJsonCloneEmitter{},
		"prs": ParseEmitter{strategy: parseStrategyClone},
		"ruk": RemoveUnknownKeysEmitter{},
	} {
		for id, want := range map[string]string{"wr": ":T_wr={}", "ro": ":Mutable<T_ro>={}"} {
			walker := newTypedWireTestWalker(refs[id], tag, emitter, refs)
			walker.Profile = scriptcProfile()
			if ts := compileText(walker).all().ts; !strings.Contains(ts, want) {
				t.Errorf("%s %s: expected %q in TS:\n%s", tag, id, want, ts)
			}
		}
	}
}

// A read-only Map or Set type has no `set` / `add` to fill it with.
func TestTypedWire_ReadonlyCollectionRestoreFillsAWritableCollection(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"str": {ID: "str", Kind: reflection.KindString},
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
	}
	refs["mm"] = collectionOf("mm", reflection.SubKindMap, makeRef("str"), makeRef("dat"))
	refs["rm"] = collectionOf("rm", reflection.SubKindMap, makeRef("str"), makeRef("dat"))
	refs["rs"] = collectionOf("rs", reflection.SubKindSet, makeRef("dat"))
	refs["rm"].Readonly, refs["rs"].Readonly = true, true
	for tag, emitter := range map[string]Emitter{
		"rjs": RestoreFromJsonCloneEmitter{},
		"cjr": CompactFromJsonEmitter{},
		"prs": ParseEmitter{strategy: parseStrategyClone},
		"prc": ParseEmitter{strategy: parseStrategyCompact},
	} {
		for id, want := range map[string]string{
			"mm": ":T_mm=new Map()",
			"rm": ":Map<T_str,T_dat>=new Map()",
			"rs": ":Set<T_dat>=new Set()",
		} {
			walker := newTypedWireTestWalker(refs[id], tag, emitter, refs)
			walker.Profile = scriptcProfile()
			code := compileText(walker).all()
			if ts := code.ts; !strings.Contains(ts, want) {
				t.Errorf("%s %s: expected %q in TS:\n%s", tag, id, want, ts)
			}
		}
	}
}

// A property only holding `undefined` has no key on a keyed wire: clone leaves it out, mutate deletes it, restore never
// reads it and writes a required one back as `undefined`.
func TestTypedWire_UndefinedOnlyPropertyHasNoKey(t *testing.T) {
	prop := func(name, ref string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"und": {ID: "und", Kind: reflection.KindUndefined},
		"vd":  {ID: "vd", Kind: reflection.KindVoid},
		"str": {ID: "str", Kind: reflection.KindString},
	}
	refs["o"] = &reflection.RunType{ID: "o", Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{prop("s", "str", false), prop("u", "und", true), prop("w", "vd", false)}}
	compile := func(tag string, emitter Emitter) string {
		walker := newTypedWireTestWalker(refs["o"], tag, emitter, refs)
		walker.Profile = scriptcProfile()
		code := compileText(walker).all()
		return code.ts
	}
	if got := compile("pjs", PrepareForJsonCloneEmitter{}); !strings.Contains(got, "return {s:v.s}") {
		t.Errorf("clone must leave both keys out:\n%s", got)
	}
	if got := compile("pj", PrepareForJsonEmitter{}); !strings.Contains(got, "delete v.u;delete v.w;") {
		t.Errorf("mutate must delete both keys:\n%s", got)
	}
	got := compile("rjs", RestoreFromJsonCloneEmitter{})
	if strings.Contains(got, "v.u") || strings.Contains(got, "v.w") || !strings.Contains(got, "{s:v.s,w:undefined}") {
		t.Errorf("restore must never read either key and write the required one back as undefined:\n%s", got)
	}
}

// A root `undefined` mutate returns the `null` itself and never reads its parameter.
func TestTypedWire_RootUndefinedMutateReturnsNull(t *testing.T) {
	rt := &reflection.RunType{ID: "und", Kind: reflection.KindUndefined}
	walker := newTypedWireTestWalker(rt, "pj", PrepareForJsonEmitter{}, map[string]*reflection.RunType{"und": rt})
	code := compileText(walker).all()
	if js := code.js; !strings.Contains(js, "{return null}") {
		t.Errorf("expected the root to return null:\n%s", js)
	}
}

// A cast read never narrows: a nullable union property casts its `typeof` operand and asserts its tag read, TS-only.
func TestTypedWire_UnionDiscOnCastReadAssertsNonNull(t *testing.T) {
	prop := func(name, ref string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"num": {ID: "num", Kind: reflection.KindNumber},
		"nul": {ID: "nul", Kind: reflection.KindNull},
		"la":  {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":  {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
	}
	refs["ma"] = &reflection.RunType{ID: "ma", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("kind", "la"), prop("n", "num")}}
	refs["mb"] = &reflection.RunType{ID: "mb", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("kind", "lb"), prop("n", "num")}}
	refs["un"] = &reflection.RunType{ID: "un", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("nul"), makeRef("ma"), makeRef("mb")}}
	refs["holder"] = &reflection.RunType{ID: "holder", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("next", "un")}}
	walker := newTypedWireTestWalker(refs["holder"], "pjs", PrepareForJsonCloneEmitter{}, refs)
	walker.Profile = scriptcProfile()
	code := compileText(walker).all()
	ts := code.ts
	if !strings.Contains(ts, ".next!.kind==='a'") {
		t.Errorf("expected the tag read to assert non-null:\n%s", ts)
	}
	if !strings.Contains(ts, ".next as object|null)==='object'") {
		t.Errorf("expected the typeof operand cast to object | null:\n%s", ts)
	}
	if js := code.js; strings.Contains(js, "!.kind") || strings.Contains(js, " as ") {
		t.Errorf("the plain JS must not change:\n%s", js)
	}
	// A lone object member has no tag test, so its guard ends at the null check.
	refs["one"] = &reflection.RunType{ID: "one", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("nul"), makeRef("ma")}}
	refs["holder1"] = &reflection.RunType{ID: "holder1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("next", "one")}}
	walker = newTypedWireTestWalker(refs["holder1"], "pjs", PrepareForJsonCloneEmitter{}, refs)
	walker.Profile = scriptcProfile()
	code = compileText(walker).all()
	if ts := code.ts; !strings.Contains(ts, "as object|null)==='object'&&v.next!==null)") {
		t.Errorf("expected a bare null check for a lone object member:\n%s", ts)
	}
}

// TS refuses a sibling's fields on a member's own type.
func TestTypedWire_UnionArmEncodesOnlyItsOwnMembersKey(t *testing.T) {
	prop := func(name, ref string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"num":  {ID: "num", Kind: reflection.KindNumber},
		"nul":  {ID: "nul", Kind: reflection.KindNull},
		"void": {ID: "void", Kind: reflection.KindVoid},
		"url":  {ID: "url", Kind: reflection.KindClass, SubKind: reflection.SubKindUrl, ClassRef: &reflection.ClassRef{Builtin: "URL"}},
		"la":   {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":   {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		"lc":   {ID: "lc", Kind: reflection.KindLiteral, Literal: "c"},
		"ld":   {ID: "ld", Kind: reflection.KindLiteral, Literal: "d"},
	}
	object := func(id string, props ...*reflection.RunType) {
		refs[id] = &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: props}
	}
	object("obj", prop("p1", "num"))
	refs["cls"] = &reflection.RunType{ID: "cls", Kind: reflection.KindClass, TypeName: "Money", Children: []*reflection.RunType{prop("p2", "num")}}
	object("ma", prop("kind", "la"), prop("f0", "url"), prop("f1", "cls"))
	object("mb", prop("kind", "lb"), prop("f0", "obj"), prop("f1", "nul"))
	object("mc", prop("kind", "lc"), prop("f0", "void"))
	object("md", prop("kind", "ld"))
	refs["un"] = &reflection.RunType{ID: "un", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("ma"), makeRef("mb"), makeRef("mc"), makeRef("md")}}
	walker := newTypedWireTestWalker(refs["un"], "pjs", PrepareForJsonCloneEmitter{}, refs)
	walker.Profile = scriptcProfile()
	code := compileText(walker).all()
	for _, want := range []string{"(v as T_ma).f0.href", "(v as T_mb).f0"} {
		if !strings.Contains(code.ts, want) {
			t.Errorf("expected %q:\n%s", want, code.ts)
		}
	}
	for _, foreign := range []string{"(v as T_mb).f0.href", "(v as T_ma).f0.p1", "(v as T_mc).f0", "(v as T_md).f0"} {
		if strings.Contains(code.ts, foreign) {
			t.Errorf("an arm must not read %q:\n%s", foreign, code.ts)
		}
	}
	// Another member's `null` still makes a class serializer's null throw.
	if !strings.Contains(code.ts, "===null)throw new Error('The serializer registered for class Money") {
		t.Errorf("expected the null check of the class serializer:\n%s", code.ts)
	}
}

// TS gives a spread `.map` no expected type: only the item function's result type keeps a tuple.
func TestTypedWire_RestItemsKeepTheirTupleType(t *testing.T) {
	member := func(ref string, position int) *reflection.RunType {
		at := position
		return &reflection.RunType{Kind: reflection.KindTupleMember, Position: &at, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{
		"num":  {ID: "num", Kind: reflection.KindNumber},
		"date": {ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
	}
	refs["obj"] = &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("date")},
	}}
	refs["pair"] = &reflection.RunType{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{member("obj", 0)}}
	refs["list"] = &reflection.RunType{ID: "list", Kind: reflection.KindArray, Child: makeRef("pair")}
	rest := member("list", 1)
	rest.Flags = []string{"rest"}
	refs["tup"] = &reflection.RunType{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{member("num", 0), rest}}
	for _, tc := range []struct {
		family  string
		emitter Emitter
		want    string
	}{
		{"ruk", RemoveUnknownKeysEmitter{}, "(e0:T_list):T_list{"},
		{"pjs", PrepareForJsonCloneEmitter{}, "(e0:T_list):W_list{"},
	} {
		walker := newTypedWireTestWalker(refs["tup"], tc.family, tc.emitter, refs)
		walker.Profile = scriptcProfile()
		code := compileText(walker).all()
		if !strings.Contains(code.ts, tc.want) {
			t.Errorf("%s: expected %q:\n%s", tc.family, tc.want, code.ts)
		}
		if strings.Contains(code.js, "T_list") || strings.Contains(code.js, "W_list") {
			t.Errorf("%s: the plain JS must not change:\n%s", tc.family, code.js)
		}
	}
}

// nullableReadRefs: optional and keyed values that may be `null`, one that may not, and a tuple in a union.
func nullableReadRefs() map[string]*reflection.RunType {
	prop := func(name, ref string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(ref)}
	}
	first := 0
	refs := map[string]*reflection.RunType{
		"nul":  {ID: "nul", Kind: reflection.KindNull},
		"str":  {ID: "str", Kind: reflection.KindString},
		"l42":  {ID: "l42", Kind: reflection.KindLiteral, Literal: 42.0},
		"la":   {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":   {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		"date": {ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
		"tup":  {ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{{Kind: reflection.KindTupleMember, Position: &first, Child: makeRef("date")}}},
	}
	union := func(id string, members ...string) {
		refs[id] = &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, member := range members {
			refs[id].Children = append(refs[id].Children, makeRef(member))
		}
	}
	object := func(id string, props ...*reflection.RunType) {
		refs[id] = &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: props}
	}
	union("sn", "str", "nul")
	union("dn", "date", "nul")
	union("tn", "tup", "nul")
	object("plain", prop("d", "dn", true), prop("s", "sn", true), prop("t", "tn", true))
	object("rec", &reflection.RunType{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("sn")})
	object("inner", prop("p", "l42", true), prop("s", "sn", true))
	object("ma", prop("kind", "la", false), prop("f0", "inner", false), prop("n", "sn", true))
	object("mb", prop("kind", "lb", false))
	union("un", "ma", "mb")
	object("lone", prop("d", "dn", true), prop("s", "sn", true), prop("e", "date", true))
	union("ln", "lone", "nul")
	return refs
}

// scriptc throws on a `!` past a `null`, and TS narrows no read through a cast.
func TestTypedWire_NullableReadsNeverAssertPastNull(t *testing.T) {
	refs := nullableReadRefs()
	for _, row := range []struct {
		root, tag  string
		emitter    Emitter
		want, lack []string
	}{
		{"plain", "pjs", PrepareForJsonCloneEmitter{}, []string{"(v.d===null)", "_r.s=v.s;", "[(v.t as T_tup)[0].toISOString()] as W_tup;"}, []string{"v.d!", "v.s!", "v.t!"}},
		{"plain", "ruk", RemoveUnknownKeysEmitter{}, []string{"=v.d as T_dn;", "_r.s=v.s;", "] as T_tup;"}, []string{"v.d!", "v.s!", "v.t!"}},
		{"rec", "pjs", PrepareForJsonCloneEmitter{}, []string{"v[k0] as T_sn"}, []string{"v[k0]!"}},
		{"rec", "ruk", RemoveUnknownKeysEmitter{}, []string{"v[k0] as T_sn"}, []string{"v[k0]!"}},
		{"un", "pjs", PrepareForJsonCloneEmitter{}, []string{"_r.p=(v as T_ma).f0.p!;", "_r.s=(v as T_ma).f0.s as T_sn;", "_o.n=(v as T_ma).n as T_sn;"}, []string{".s!", ".n!"}},
		{"ln", "pjs", PrepareForJsonCloneEmitter{}, []string{"((v as T_lone).e as Date).toISOString()", "(v as T_lone).s as T_sn"}, []string{".s!"}},
	} {
		walker := newTypedWireTestWalker(refs[row.root], row.tag, row.emitter, refs)
		walker.Profile = scriptcProfile()
		code := compileText(walker).all()
		for _, want := range row.want {
			if !strings.Contains(code.ts, want) {
				t.Errorf("%s %s: expected %q:\n%s", row.tag, row.root, want, code.ts)
			}
		}
		for _, assert := range nonNullReads(code.ts) {
			for _, lack := range row.lack {
				if strings.HasSuffix(assert, lack) {
					t.Errorf("%s %s: must not write %q:\n%s", row.tag, row.root, lack, code.ts)
				}
			}
		}
		if strings.Contains(code.js, " as ") || len(nonNullReads(code.js)) > 0 {
			t.Errorf("%s %s: the plain JS holds types:\n%s", row.tag, row.root, code.js)
		}
	}
}

// nonNullReads lists every `x!` of a print.
func nonNullReads(print string) []string {
	file := parsePrint(print, core.ScriptKindTS)
	var reads []string
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if ast.IsNonNullExpression(node) {
			reads = append(reads, scanner.GetSourceTextOfNodeFromSourceFile(file, node, false))
		}
		return node.ForEachChild(visit)
	}
	file.AsNode().ForEachChild(visit)
	return reads
}

// A batch root slot may hold `null`, and a hoisted helper loses the slot's null check.
func TestTypedWire_BatchNullSlotAssertsNonNullInItsHelpers(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"date": {ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
	}
	refs["obj"] = &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("date")},
		{Kind: reflection.KindPropertySignature, Name: "b", IsSafeName: true, Optional: true, Child: makeRef("date")},
	}}
	first, second := 0, 1
	refs["tup"] = &reflection.RunType{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &first, Child: makeRef("obj")},
		{Kind: reflection.KindTupleMember, Position: &second, Flags: []string{"rest"}, Child: makeRef("obj")},
	}}
	walker := newTypedWireTestWalker(refs["tup"], "pjs", PrepareForJsonCloneEmitter{}, refs)
	walker.Profile = scriptcProfile()
	walker.FixedTuples = true
	code := compileText(walker).all()
	if !strings.Contains(code.ts, "v[0]!.b") || strings.Contains(code.ts, "v[0].") {
		t.Errorf("expected every read of the slot to assert non-null:\n%s", code.ts)
	}
	if strings.Contains(code.js, "!.") {
		t.Errorf("the plain JS must not change:\n%s", code.js)
	}
}

// mixed-index-signature-write: the copy is typed `any`.
func TestTypedWire_RemoveUnknownKeysMixedIndexSigUntypedCopy(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"num": {ID: "num", Kind: reflection.KindNumber},
		"str": {ID: "str", Kind: reflection.KindString},
	}
	refs["mix"] = &reflection.RunType{ID: "mix", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("num")},
		{Kind: reflection.KindIndexSignature, Child: makeRef("str")},
	}}
	walker := newTypedWireTestWalker(refs["mix"], "ruk", RemoveUnknownKeysEmitter{}, refs)
	walker.Profile = scriptcProfile()
	code := compileText(walker).inner
	if ts := code.ts; !strings.Contains(ts, "const _r:any={a:v.a}") {
		t.Errorf("expected an untyped copy:\n%s", ts)
	}
	if js := code.js; !strings.Contains(js, "const _r={a:v.a}") {
		t.Errorf("the plain JS must not change:\n%s", js)
	}
}

// A patternProperties object prints no index signature in its T or W, so its keyed writes stay untyped.
func TestTypedWire_PatternPropsObjectStaysUntyped(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"str":  {ID: "str", Kind: reflection.KindString},
		"num":  {ID: "num", Kind: reflection.KindNumber},
		"date": {ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
	}
	refs["pat"] = &reflection.RunType{ID: "pat", Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{{Kind: reflection.KindPropertySignature, Name: "id", IsSafeName: true, Child: makeRef("str")}}}
	refs["pat"].PatternProps = []*reflection.PatternPropCheck{
		{Source: "^d_", Key: makeRef("str"), Value: makeRef("date")},
		{Source: "^n_", Key: makeRef("str"), Value: makeRef("num")},
	}
	for _, family := range []struct {
		tag     string
		emitter Emitter
	}{
		{"pjs", PrepareForJsonCloneEmitter{}},
		{"cj", CompactForJsonEmitter{}},
		{"rjs", RestoreFromJsonCloneEmitter{}},
		{"prs", ParseEmitter{strategy: parseStrategyClone}},
		{"ruk", RemoveUnknownKeysEmitter{}},
	} {
		for _, scriptc := range []bool{false, true} {
			walker := newTypedWireTestWalker(refs["pat"], family.tag, family.emitter, refs)
			walker.Profile = typedProfile(scriptc)
			code := compileText(walker).inner
			if ts := code.ts; !strings.Contains(ts, family.tag+"_pat(v:any):any{") {
				t.Errorf("%s scriptc=%v: expected an untyped body:\n%s", family.tag, scriptc, ts)
			}
		}
	}
}

// A Set of a branded string (`string & {x: number}`) casts its items one by one, in both wire forms:
// `new Set(v)` is a Set<string>, which TS refuses as T_<id>.
func TestTypedWire_BrandedSetRestoreCastsItems(t *testing.T) {
	refs := map[string]*reflection.RunType{"num": {ID: "num", Kind: reflection.KindNumber}}
	refs["bx"] = &reflection.RunType{ID: "bx", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "x", IsSafeName: true, Child: makeRef("num")},
	}}
	refs["brand"] = &reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{makeRef("bx")}}
	refs["set"] = &reflection.RunType{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet,
		Arguments: []*reflection.RunType{{Kind: reflection.KindParameter, Child: makeRef("brand")}}}
	for tag, emitter := range map[string]Emitter{"rjs": RestoreFromJsonCloneEmitter{}, "cjr": CompactFromJsonEmitter{}} {
		walker := newTypedWireTestWalker(refs["set"], tag, emitter, refs)
		code := compileText(walker).all()
		ts := code.ts
		if strings.Contains(ts, "new Set(v)") || !strings.Contains(ts, ".add(el0 as T_brand)") {
			t.Errorf("%s: expected each item cast to T_brand:\n%s", tag, ts)
		}
	}
}

// keyed-write-order: scriptc writes a typed object's keys in its type's order, so a compact encoder writing an optional
// member after a required one declared below it builds an any _r, which keeps the order its keys are set in. The same
// keys in write order, clone, and the scriptc target keep the typed _r. The body stays typed either way.
func TestTypedWire_KeyedWriteOrderBuildsDynamicObject(t *testing.T) {
	prop := func(name, ref string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(ref)}
	}
	refs := map[string]*reflection.RunType{"num": {ID: "num", Kind: reflection.KindNumber}, "unk": {ID: "unk", Kind: reflection.KindUnknown}}
	refs["above"] = &reflection.RunType{ID: "above", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("a", "unk", true), prop("b", "num", false)}}
	refs["below"] = &reflection.RunType{ID: "below", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("b", "num", false), prop("a", "unk", true)}}
	refs["inherited"] = objectOf("inherited", prop("toString", "num", false), prop("b", "unk", false))
	for tag, emitter := range map[string]Emitter{"pjs": PrepareForJsonCloneEmitter{}, "cj": CompactForJsonEmitter{}} {
		for _, scriptcTarget := range []bool{false, true} {
			for id, reorders := range map[string]bool{"above": true, "below": false, "inherited": false} {
				walker := newTypedWireTestWalker(refs[id], tag, emitter, refs)
				walker.Profile = typedProfile(scriptcTarget)
				code := compileText(walker).inner
				ts := code.ts
				first := "b:v.b"
				if id == "inherited" {
					first = "toString:v.toString,b:v.b"
				}
				want := "const _r:" + codenode.Named(familyWireName(tag, id)).Src() + "={" + first + "};"
				if reorders && !scriptcTarget && tag == "cj" {
					want = "const _r:any={b:v.b as any};"
				}
				if !strings.Contains(ts, want) || walker.useLooseInner() {
					t.Errorf("%s %s scriptc=%v: want typed body with %q:\n%s", tag, id, scriptcTarget, want, ts)
				}
				if strings.Contains(code.js, "any") {
					t.Errorf("%s %s: casts leak into the JS slot:\n%s", tag, id, code.js)
				}
			}
		}
	}
}

// A typed parse child with the root's ID decodes through a call to the root, never inline.
func TestTypedWire_ParseRecursiveChildCallsTheRoot(t *testing.T) {
	node := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("node")},
	}}
	body := renderTypedWireModule(t, protocol.Dump{RunTypes: []*reflection.RunType{node}}, "parseClone")
	if !strings.Contains(body, "_node(el0)") {
		t.Errorf("next must decode through a call to the root parse:\n%s", body)
	}
}

// A dependency child of the typed parse walk keeps its call: a bare `v.a` would leave the member unparsed.
func TestTypedWire_ParseDependencyMemberKeepsItsCall(t *testing.T) {
	rec := &reflection.RunType{ID: "rec", Kind: reflection.KindObjectLiteral, TypeName: "Rec", IsCircular: true,
		Children: []*reflection.RunType{lifetimeProperty("pNext", "next", "rec", true)}}
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{lifetimeProperty("pA", "a", "rec", false)}}
	refs := map[string]*reflection.RunType{"rec": rec, "root": root}
	walker := newTypedWireTestWalker(root, "prs", ParseEmitter{strategy: parseStrategyClone}, refs)
	compiled := compileText(walker)
	if js := compiled.inner.js; !strings.Contains(js, "return {a:ctxFn0(v)}") {
		t.Errorf("a must parse through its hoisted dependency call:\n%s", js)
	}
	if !strings.Contains(compiled.lines.js, "{try{return rec.fn(v.a)}") {
		t.Errorf("the hoisted call must parse v.a with rec:\n%s", compiled.lines)
	}
}
