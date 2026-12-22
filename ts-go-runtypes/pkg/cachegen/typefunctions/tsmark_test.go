package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/target"
)

// TestTsSignature_EveryFamilyHasARow: every emitted family tag types its fn, with one inner arg type per emitter arg, and
// no row names a tag nothing emits.
func TestTsSignature_EveryFamilyHasARow(t *testing.T) {
	emitted := map[string]int{}
	for _, spec := range Families {
		emitted[spec.Settings.Tag] = len(spec.Emitter.Args())
	}
	for _, variant := range operations.AllFnVariants() {
		if variant.Op.FamilyTag != "" {
			continue
		}
		tag, ok := constants.JsonCompositeTag(variant.Op.Name, variant.Strategy)
		if !ok {
			t.Fatalf("composite %s|%s has no tag", variant.Op.Name, variant.Strategy)
		}
		emitted[tag] = 1
	}
	for tag, argCount := range emitted {
		sig, ok := signatureFor(tag)
		if !ok {
			t.Errorf("family %q has no TS signature row", tag)
			continue
		}
		if len(sig.innerArgs) != argCount {
			t.Errorf("family %q types %d inner args, its emitter takes %d", tag, len(sig.innerArgs), argCount)
		}
	}
	for tag := range familySignatures {
		if _, ok := emitted[tag]; !ok {
			t.Errorf("signature row %q names no emitted family", tag)
		}
	}
}

func TestTsMarks_SplitJsAndTs(t *testing.T) {
	typed := &Walker{Typed: true}
	marked := "function f(v" + typed.tsAnn(": any") + ")" + typed.tsAnn(": v is T_x") + "{return true}"
	if got := JsText(marked); got != "function f(v){return true}" {
		t.Errorf("JsText = %q", got)
	}
	if got := TsText(marked); got != "function f(v: any): v is T_x{return true}" {
		t.Errorf("TsText = %q", got)
	}
	if untyped := (&Walker{}).tsAnn(": any"); untyped != "" {
		t.Errorf("an untyped walker marked %q", untyped)
	}
}

// TestTsMarks_QuotedLiteralNeverHoldsAMark: a user literal carrying the mark byte is escaped, so JsText cannot cut it.
func TestTsMarks_QuotedLiteralNeverHoldsAMark(t *testing.T) {
	if quoted := quoteJS("a" + tsMark + "b"); JsText(quoted) != quoted {
		t.Errorf("quoted literal %q holds a raw mark", quoted)
	}
}

// unknownInputTags take `unknown` by contract when not typed-input: validators and the wire-side readers.
var unknownInputTags = map[string]bool{
	"val": true, "vst": true, "vuk": true, "verr": true, "vest": true, "veuk": true,
	"rjs": true, "prs": true, "prst": true, "pruk": true,
	"rj": true, "cjr": true, "prm": true, "prmt": true, "prmk": true, "prc": true, "prck": true,
}

// TestLookupSignature: every in-scope family's dep lookup is the child's own signature, never `any` or `...rest`.
func TestLookupSignature(t *testing.T) {
	expected := map[string]string{
		"val":    "(v: unknown) => v is T_abc1234",
		"val|I":  "(v: T_abc1234) => boolean",
		"verr":   "(v: unknown, ...rest: any[]) => RTValidationError[]",
		"verr|I": "(v: T_abc1234, ...rest: any[]) => RTValidationError[]",
		"pjs":    "(v: T_abc1234) => W_abc1234",
		"ruk":    "(v: T_abc1234) => T_abc1234",
		"fmt":    "(v: T_abc1234) => T_abc1234",
		"jeCL":   "(v: T_abc1234) => string | undefined",
		"jdCL":   "(s: string) => T_abc1234",
		"rjs":    "(v: unknown) => T_abc1234",
		"rjs|I":  "(v: W_abc1234) => T_abc1234",
		"prs|I":  "(v: W_abc1234) => T_abc1234",
		"csr":    "(v: T_abc1234) => string | null",
		"jsc":    "() => JsonSchemaDoc",
		"cj":     "(v: T_abc1234) => C_abc1234",
		"cjr|I":  "(v: C_abc1234) => T_abc1234",
	}
	seen := map[string]bool{}
	for _, variant := range operations.AllFnVariants() {
		tag, typeID, typedInput := keyFamily(variant.FnHash + "_abc1234")
		if tag == "" {
			continue
		}
		got := lookupTypeText(variant.FnHash + "_abc1234")
		name := tag
		if typedInput {
			name += "|I"
		}
		if want, ok := expected[name]; ok {
			seen[name] = true
			if got != want {
				t.Errorf("the lookup of (%s) = %q, want %q", name, got, want)
			}
		}
		if looseLookupTags[tag] || errorCollectorTags[tag] {
			continue
		}
		if want := fnTypeText(tag, refsOf(typeID), typedInput); got != want {
			t.Errorf("the lookup of (%s) = %q, not its own signature %q", name, got, want)
		}
		if strings.Contains(got, "any") || strings.Contains(got, "...rest") {
			t.Errorf("the lookup of (%s) = %q is untyped", name, got)
		}
		if strings.Contains(got, "unknown") && (typedInput || !unknownInputTags[tag]) {
			t.Errorf("the lookup of (%s) = %q takes unknown outside the unknown-input contract", name, got)
		}
	}
	for name := range expected {
		if !seen[name] {
			t.Errorf("no registry variant decodes to %s", name)
		}
	}
	if got := lookupTypeText("@acme/app:x"); got != "" {
		t.Errorf("a pure-fn key typed as %q", got)
	}
}

// TestTsSignature_InScopeRowsAreNotLoose: only the mutate rows and the plain compact readers still cast their any-typed body.
func TestTsSignature_InScopeRowsAreNotLoose(t *testing.T) {
	stillLoose := map[string]bool{"rj": true, "cjr": true, "prm": true, "prmt": true, "prmk": true, "prc": true, "prck": true,
		"jeMU": true, "jdMU": true, "jpMU": true, "jpMUS": true, "jpMUU": true,
		// The plain wire-side readers' own body can't prove T (a template literal check narrows to string only);
		// under scriptc it is replaced by a typed delegate wherever the I sibling is live (typed_delegate.go).
		"rjs": true, "prs": true, "prst": true, "pruk": true,
		// A schema literal typed as the recursive JsonSchemaDoc union throws in scriptc.
		"jsc": true}
	for tag, sig := range familySignatures {
		if sig.loose && !stillLoose[tag] {
			t.Errorf("in-scope family %q is still loose", tag)
		}
	}
}

func TestCloneTypeAnn_TypesRemoveUnknownKeysAccumulator(t *testing.T) {
	rt := &reflection.RunType{ID: "abc1234"}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
		want    string
	}{
		{"pjs", PrepareForJsonCloneEmitter{}, ": W_abc1234"},
		{"ruk", RemoveUnknownKeysEmitter{shared: sharedValuesWarn}, ": T_abc1234"},
		{"ruks", RemoveUnknownKeysEmitter{shared: sharedValuesShare}, ": T_abc1234"},
		{"rukr", RemoveUnknownKeysEmitter{shared: sharedValuesRefuse}, ": T_abc1234"},
		{"val", ValidateEmitter{}, ""},
	} {
		ctx := &EmitContext{walker: &Walker{Typed: true, FamilyTag: tc.tag, options: tc.emitter.FamilyOptions()}}
		got := TsText(cloneTypeAnn(rt, ctx, ": ").Src())
		if got != tc.want {
			t.Errorf("cloneTypeAnn(%q) = %q, want %q", tc.tag, got, tc.want)
		}
		if js := JsText(cloneTypeAnn(rt, ctx, ": ").Src()); js != "" {
			t.Errorf("cloneTypeAnn(%q) leaked into JS: %q", tc.tag, js)
		}
	}
}

func TestRemoveUnknownKeys_NativeIterableUsesForOf(t *testing.T) {
	dateRT := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	strRT := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	mapRT := &reflection.RunType{
		ID:      "m1",
		Kind:    reflection.KindClass,
		SubKind: reflection.SubKindMap,
		Arguments: []*reflection.RunType{
			{Child: strRT},
			{Child: dateRT},
		},
	}
	mapNilKeyRT := &reflection.RunType{
		ID:      "m2",
		Kind:    reflection.KindClass,
		SubKind: reflection.SubKindMap,
		Arguments: []*reflection.RunType{
			nil,
			{Child: dateRT},
		},
	}
	setRT := &reflection.RunType{
		ID:      "set1",
		Kind:    reflection.KindClass,
		SubKind: reflection.SubKindSet,
		Arguments: []*reflection.RunType{
			{Child: dateRT},
		},
	}
	for _, tc := range []struct {
		name string
		rt   *reflection.RunType
		want string
	}{
		{"Map", mapRT, ".set("},
		{"MapNilKey", mapNilKeyRT, ".set(e0[0],"},
		{"Set", setRT, ".add("},
	} {
		walker := NewWalker(tc.rt, "ruk_"+tc.rt.ID, RemoveUnknownKeysEmitter{})
		walker.FamilyTag = "ruk"
		walker.Typed = true
		innerFnDecl := compileText(walker).inner
		got := TsText(innerFnDecl)
		if !strings.Contains(got, "for (const ") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want for-of loop with %q", tc.name, got, tc.want)
		}
		if strings.Contains(got, "Array.from(") {
			t.Errorf("%s: emitted Array.from in %q", tc.name, got)
		}
	}
}

func TestRemoveUnknownKeys_TypedObjectAccumulator(t *testing.T) {
	strRT := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	objRT := &reflection.RunType{
		ID:   "obj1",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: "req", IsSafeName: true, Child: strRT},
			{Kind: reflection.KindPropertySignature, Name: "opt", IsSafeName: true, Child: strRT, Optional: true},
		},
	}
	for _, tag := range []string{"ruk"} {
		walker := NewWalker(objRT, tag+"_"+objRT.ID, RemoveUnknownKeysEmitter{})
		walker.FamilyTag = tag
		walker.Typed = true
		innerFnDecl := compileText(walker).inner
		tsCode := TsText(innerFnDecl)
		if !strings.Contains(tsCode, "const _r: T_obj1") {
			t.Errorf("%s: expected typed accumulator in TS output, got:\n%s", tag, tsCode)
		}
		jsCode := JsText(innerFnDecl)
		if !strings.Contains(jsCode, "const _r={") {
			t.Errorf("%s: expected untyped accumulator in JS output, got:\n%s", tag, jsCode)
		}
	}

	withMethod := &reflection.RunType{
		ID:   "obj2",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: "req", IsSafeName: true, Child: strRT},
			{Kind: reflection.KindPropertySignature, Name: "opt", IsSafeName: true, Child: strRT, Optional: true},
			{Kind: reflection.KindMethodSignature, Name: "greet", IsSafeName: true},
		},
	}
	methodWalker := NewWalker(withMethod, "ruk_"+withMethod.ID, RemoveUnknownKeysEmitter{})
	methodWalker.FamilyTag = "ruk"
	methodWalker.Typed = true
	methodFnDecl := compileText(methodWalker).inner
	if got := TsText(methodFnDecl); strings.Contains(got, "_r: T_obj2") {
		t.Errorf("object with shared method must not annotate _r with T_obj2, got:\n%s", got)
	}

	fnRT := &reflection.RunType{ID: "fn1", Kind: reflection.KindFunction}
	symRT := &reflection.RunType{ID: "sym1", Kind: reflection.KindSymbol}
	for _, propCase := range []struct {
		id   string
		prop *reflection.RunType
	}{
		{"objFn", &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "cb", IsSafeName: true, Child: fnRT}},
		{"objSym", &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "tag", IsSafeName: true, Child: symRT, Optional: true}},
		{"objRo", &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "locked", IsSafeName: true, Child: strRT, Optional: true, Readonly: true}},
	} {
		withNonData := &reflection.RunType{
			ID:   propCase.id,
			Kind: reflection.KindObjectLiteral,
			Children: []*reflection.RunType{
				{Kind: reflection.KindPropertySignature, Name: "req", IsSafeName: true, Child: strRT},
				{Kind: reflection.KindPropertySignature, Name: "opt", IsSafeName: true, Child: strRT, Optional: true},
				propCase.prop,
			},
		}
		nonDataWalker := NewWalker(withNonData, "ruk_"+withNonData.ID, RemoveUnknownKeysEmitter{})
		nonDataWalker.FamilyTag = "ruk"
		nonDataWalker.Typed = true
		nonDataDecl := compileText(nonDataWalker).inner
		if got := TsText(nonDataDecl); strings.Contains(got, "_r: T_"+propCase.id) {
			t.Errorf("object with non-data prop (%s) must not annotate _r with T_%s, got:\n%s", propCase.id, propCase.id, got)
		}
		if propCase.id == "objRo" {
			pjsWalker := NewWalker(withNonData, "pjs_"+withNonData.ID, PrepareForJsonCloneEmitter{})
			pjsWalker.FamilyTag = "pjs"
			pjsWalker.Typed = true
			pjsDecl := compileText(pjsWalker).inner
			if got := TsText(pjsDecl); !strings.Contains(got, ": W_objRo") {
				t.Errorf("pjs object with optional readonly prop must keep : W_objRo (W_ strips readonly), got:\n%s", got)
			}
		}
	}

	withCtor := &reflection.RunType{
		ID:   "obj3",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: "ok", IsSafeName: true, Child: strRT},
			{Kind: reflection.KindPropertySignature, Name: "constructor", IsSafeName: true, Child: strRT, Optional: true},
		},
	}
	ctorWalker := NewWalker(withCtor, "ruk_"+withCtor.ID, RemoveUnknownKeysEmitter{})
	ctorWalker.FamilyTag = "ruk"
	ctorWalker.Typed = true
	ctorFnDecl := compileText(ctorWalker).inner
	if got := TsText(ctorFnDecl); !strings.Contains(got, "_r: T_obj3={ok:v.ok} as unknown as T_obj3") {
		t.Errorf("object with optional constructor prop must type _r with init cast, got:\n%s", got)
	}

	restoreWalker := NewWalker(withCtor, "rjs_"+withCtor.ID, RestoreFromJsonCloneEmitter{})
	restoreWalker.FamilyTag = "rjs"
	restoreWalker.Typed = true
	restoreDecl := compileText(restoreWalker).inner
	if got := TsText(restoreDecl); !strings.Contains(got, ": T_obj3 = {ok:v.ok} as unknown as T_obj3") {
		t.Errorf("restore clone with optional constructor prop must type r with init cast, got:\n%s", got)
	}

	ctxWalker := NewWalker(objRT, "ruk_"+objRT.ID, RemoveUnknownKeysEmitter{})
	ctxWalker.Typed = true
	ctxWalker.createFnInContext(textBlock("return [1, v];"), argumentList("v"), argumentList("v"))
	ctxCode := declaredLines(ctxWalker)
	if got := TsText(ctxCode); !strings.Contains(got, "function(v): any{") {
		t.Errorf("typed ctxFn must annotate : any return type, got:\n%s", got)
	}
	if got := JsText(ctxCode); strings.Contains(got, ": any") {
		t.Errorf("JS ctxFn must not carry : any annotation, got:\n%s", got)
	}
}

func TestTypedInput_SignaturesAndCtxFn(t *testing.T) {
	if got := fnTypeText("val", refsOf("obj1"), true); got != "(v: T_obj1) => boolean" {
		t.Errorf("the type of (val, true) = %q", got)
	}
	if got := fnTypeText("verr", refsOf("obj1"), true); got != "(v: T_obj1, pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[]" {
		t.Errorf("the type of (verr, true) = %q", got)
	}
	valOp, _ := operations.ByName("validate")
	typedKey := operations.FnHashFor(valOp, []string{constants.TypedInputOption}, "", false) + "_obj1"
	if got := lookupTypeText(typedKey); got != "(v: T_obj1) => boolean" {
		t.Errorf("the lookup of (typedInput validate) = %q", got)
	}
	objRT := &reflection.RunType{ID: "obj1", Kind: reflection.KindObjectLiteral}
	ctxWalker := NewWalker(objRT, typedKey, ValidateEmitter{})
	ctxWalker.FamilyTag = "val"
	ctxWalker.Typed = true
	ctxWalker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
	ctxWalker.createFnInContext(textBlock("return true;"), []*codenode.Accessor{codenode.Argument("v"), codenode.Counter("i0", 0)}, []*codenode.Accessor{codenode.Argument("v"), codenode.Counter("i0", 0)})
	ctxCode := declaredLines(ctxWalker)
	if got := TsText(ctxCode); !strings.Contains(got, "function(v: T_obj1,i0: number): boolean{") {
		t.Errorf("typedInput ctxFn must type v and i0, got:\n%s", got)
	}
	if got := JsText(ctxCode); strings.Contains(got, "T_obj1") || strings.Contains(got, ": number") {
		t.Errorf("JS ctxFn must strip types, got:\n%s", got)
	}
}

// A compact walk casts to the compact wire C_<id>, never the clone W_<id>; a plain compact decode reads no wire type.
func TestWireNameOf_FollowsTheWalkWireForm(t *testing.T) {
	pos1 := 1
	objRT := &reflection.RunType{ID: "ob1", Kind: reflection.KindObjectLiteral}
	restMember := &reflection.RunType{Kind: reflection.KindTupleMember, Position: &pos1, Flags: []string{"rest"}, Child: objRT}
	tupleRT := &reflection.RunType{ID: "tup1", Kind: reflection.KindTuple, Children: []*reflection.RunType{restMember}}
	for _, row := range []struct {
		tag        string
		emitter    Emitter
		typedInput bool
		want       string
	}{
		{"pjs", PrepareForJsonCloneEmitter{}, false, "W_ob1"},
		{"cj", CompactForJsonEmitter{}, false, "C_ob1"},
		{"cjr", CompactFromJsonEmitter{}, false, ""},
		{"cjr", CompactFromJsonEmitter{}, true, "C_ob1"},
	} {
		walker := NewWalker(tupleRT, "fn_tup1", row.emitter)
		walker.FamilyTag = row.tag
		walker.VariantOptions = map[string]bool{constants.TypedInputOption: row.typedInput}
		walker.RefTable = map[string]*reflection.RunType{"ob1": objRT, "tup1": tupleRT}
		walker.Typed = true
		walker.FixedTuples = true
		ctx := &EmitContext{walker: walker}
		if got := codenode.Named(wireNameOf(objRT, ctx)).Src(); got != row.want {
			t.Errorf("%s typedInput=%v: wireNameOf = %q, want %q", row.tag, row.typedInput, got, row.want)
		}
	}
}

func TestFixedTuplesNullPlaceholder_TypedRestAndEncoder(t *testing.T) {
	pos1 := 1
	dateRT := &reflection.RunType{ID: "dt1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	restMember := &reflection.RunType{Kind: reflection.KindTupleMember, Position: &pos1, Flags: []string{"rest"}, Child: dateRT}
	tupleRT := &reflection.RunType{ID: "tup1", Kind: reflection.KindTuple, Children: []*reflection.RunType{restMember}}
	refTable := map[string]*reflection.RunType{"dt1": dateRT, "tup1": tupleRT}

	walker := NewWalker(tupleRT, "pjs_tup1", PrepareForJsonCloneEmitter{})
	walker.RefTable = refTable
	walker.FamilyTag = "pjs"
	walker.Typed = true
	walker.FixedTuples = true
	walker.pushStack(tupleRT)
	ctx := &EmitContext{walker: walker}

	nullRest, ok := restSlicePrepareForJsonClone(restMember, ctx, codenode.Argument("v"), true)
	if !ok {
		t.Fatal("restSlicePrepareForJsonClone(skipNull=true) returned ok=false")
	}
	if got := TsText(nullRest.Src()); got != "(v.slice(1) as (null | T_dt1)[]).map(function(e0: null | T_dt1){return (e0 === null ? null : e0.toISOString()) as null | W_dt1})" {
		t.Errorf("skipNull=true must type the rest element and cast the placeholder to its wire, got:\n%s", got)
	}
	if got := JsText(nullRest.Src()); got != "v.slice(1).map(function(e0){return e0 === null ? null : e0.toISOString()})" {
		t.Errorf("skipNull=true JS must keep the plain placeholder body, got:\n%s", got)
	}
	typedRest, ok := restSlicePrepareForJsonClone(restMember, ctx, codenode.Argument("v"), false)
	if !ok {
		t.Fatal("restSlicePrepareForJsonClone(skipNull=false) returned ok=false")
	}
	if got := TsText(typedRest.Src()); !strings.Contains(got, "as T_dt1[]") || !strings.Contains(got, ": T_dt1") {
		t.Errorf("skipNull=false must keep rest element typed, got:\n%s", got)
	}

	comp, ok := constants.JsonCompositeByTag("jeCL")
	if !ok {
		t.Fatal("missing jeCL composite")
	}
	entry := collectJsonCompositeEntry(tupleRT, "jeCL", comp, RenderOpts{
		EmitMode:    constants.EmitTS,
		FixedTuples: true,
		RefTable:    refTable,
	}, nil, refTable, nil, false)
	if entry == nil || len(entry.Args) < 7 {
		t.Fatalf("expected non-noop jeCL entry, got %+v", entry)
	}
	body := entry.Args[6]
	if !strings.Contains(body, "=> [(null | W_tup1[0][number])[]]>") || !strings.Contains(body, "(v: [...(null | T_tup1[0])[]]): string | undefined") {
		t.Errorf("fixedTuples root tuple jeCL must read its typed wire, placeholders included, got:\n%s", body)
	}
}

func TestTypedWireParse_BreaksNonRootObjectCycle(t *testing.T) {
	innerObj := &reflection.RunType{ID: "cyc1", Kind: reflection.KindObjectLiteral}
	selfProp := &reflection.RunType{
		Kind:     reflection.KindProperty,
		Name:     "next",
		Optional: true,
		Child:    makeRef("cyc1"),
	}
	innerObj.Children = []*reflection.RunType{selfProp}
	rootObj := &reflection.RunType{
		ID:   "wrap1",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindProperty, Name: "node", Child: makeRef("cyc1")},
		},
	}
	refTable := map[string]*reflection.RunType{"cyc1": innerObj, "wrap1": rootObj}

	prsOp, _ := operations.ByName("parseClone")
	key := operations.FnHashFor(prsOp, []string{constants.TypedInputOption}, "", false) + "_wrap1"
	w := NewWalker(rootObj, key, ParseEmitter{})
	w.RefTable = refTable
	w.FamilyTag = "prs"
	w.Typed = true
	w.VariantOptions = map[string]bool{constants.TypedInputOption: true}
	if compileText(w).inner == "" {
		t.Fatal("expected non-empty compiled code for wrapper around cyclic object")
	}
}

// Only a fixedTuples root tuple slot that cannot hold null takes `null |`; every other root keeps T_<id> / W_<id>.
func TestPlaceholderRefs_OnlyNullFreeRootTupleSlots(t *testing.T) {
	pos0, pos1 := 0, 1
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	nullRT := &reflection.RunType{ID: "nul", Kind: reflection.KindNull}
	strOrNull := &reflection.RunType{ID: "son", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("nul")}}
	member := func(pos *int, child string, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Position: pos, Child: makeRef(child), Flags: flags}
	}
	mixed := &reflection.RunType{ID: "mix", Kind: reflection.KindTuple, Children: []*reflection.RunType{member(&pos0, "son"), member(&pos1, "str")}}
	nullable := &reflection.RunType{ID: "nbl", Kind: reflection.KindTuple, Children: []*reflection.RunType{member(&pos0, "son")}}
	middleRest := &reflection.RunType{ID: "mid", Kind: reflection.KindTuple, Children: []*reflection.RunType{member(&pos0, "str", "rest"), member(&pos1, "str")}}
	refTable := map[string]*reflection.RunType{"str": strRT, "nul": nullRT, "son": strOrNull, "mix": mixed, "nbl": nullable, "mid": middleRest}
	refsFor := func(rt *reflection.RunType, fixedTuples bool) typeRefs {
		return placeholderRefs(rt, &EmitContext{walker: &Walker{FixedTuples: fixedTuples, RefTable: refTable}})
	}

	got := refsFor(mixed, true)
	if got.input.Src() != "[T_mix[0], null | T_mix[1]]" || got.wire.Src() != "[W_mix[0], null | W_mix[1]]" || got.compact.Src() != "[C_mix[0], null | C_mix[1]]" {
		t.Errorf("mixed tuple: input %q, wire %q, compact %q", got.input.Src(), got.wire.Src(), got.compact.Src())
	}
	if fn := fnTypeText("val", got, false); fn != "(v: unknown) => v is T_mix" {
		t.Errorf("a validator keeps its own type, got %q", fn)
	}
	if fn := fnTypeText("jdCL", got, false); fn != "(s: string) => T_mix" {
		t.Errorf("a decoder keeps its own type, got %q", fn)
	}
	for name, refs := range map[string]typeRefs{
		"no fixedTuples": refsFor(mixed, false),
		"nullable slots": refsFor(nullable, true),
		"middle rest":    refsFor(middleRest, true),
		"not a tuple":    refsFor(strRT, true),
	} {
		if plain := refsOf(refs.id); refs != plain {
			t.Errorf("%s: got %+v, want %+v", name, refs, plain)
		}
	}
}

// T_<id> has no member holding non-data deeper inside (`b: symbol[]`): a data-only copy leaves it out, JS copies it.
func TestRemoveUnknownKeys_DeepNonDataMemberFollowsTheProfile(t *testing.T) {
	refs := map[string]*reflection.RunType{
		"str":  {ID: "str", Kind: reflection.KindString},
		"sym":  {ID: "sym", Kind: reflection.KindSymbol},
		"syms": {ID: "syms", Kind: reflection.KindArray, Child: makeRef("sym")},
	}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindPropertySignature, Name: "b", IsSafeName: true, Child: makeRef("syms")},
	}}
	for _, tc := range []struct {
		name    string
		profile target.Profile
		keepsB  bool
	}{
		{"js", target.Profile{}, true},
		{"scriptc", scriptcProfile(), false},
	} {
		walker := newTypedWireTestWalker(obj, "ruk", RemoveUnknownKeysEmitter{}, refs)
		walker.VariantOptions = nil
		walker.Profile = tc.profile
		code := compileText(walker).all()
		js := JsText(code)
		if got := strings.Contains(js, "v.b"); got != tc.keepsB {
			t.Errorf("%s: copy reads v.b = %v, want %v:\n%s", tc.name, got, tc.keepsB, js)
		}
	}
}

// A typed compact decoder reads C_<id>; a never-written child swaps that input for unknown, like the clone one.
func TestNeverWire_CompactDecoder(t *testing.T) {
	op, _ := operations.ByName("compactFromJson")
	key := operations.FnHashFor(op, []string{constants.TypedInputOption}, "", false) + "_obj1"
	if got := lookupTypeText(key); got != "(v: C_obj1) => T_obj1" {
		t.Fatalf("the lookup of (typed cjr) = %q", got)
	}
	sig, _ := lookupSignature(key)
	if got := TsText(sig.neverWire().fnType("", refsOf("obj1"), "").Src()); got != "(v: unknown) => T_obj1" {
		t.Errorf("the never-wire lookup of (typed cjr) = %q", got)
	}
}

// TestTypeRefsIn_IgnoresARefInsideACacheKey: found by the typed-emit fuzz lane, a noop encoder `tx9T_<id>` spells
// `T_<id>` inside its own key and imported a type it never used (noUnusedLocals).
func TestTypeRefsIn_IgnoresARefInsideACacheKey(t *testing.T) {
	encoder, _ := operations.ByName("jsonEncoder")
	key := operations.FnHashFor(encoder, nil, "clone", false) + "_abc1234"
	if got := TypeRefsIn(key, nil, "'"+key+"','literal',,true"); len(got) != 0 {
		t.Errorf("TypeRefsIn = %v, want none", got)
	}
	if got := TypeRefsIn(key, nil, "(v: T_abc1234) => string"); len(got) != 1 {
		t.Errorf("TypeRefsIn = %v, want the root", got)
	}
}
