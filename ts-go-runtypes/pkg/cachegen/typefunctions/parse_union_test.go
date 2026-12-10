package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseWithEmitter(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, emitter Emitter) (string, bool) {
	t.Helper()
	walker := NewWalker(root, "prs_"+root.ID, emitter)
	walker.RefTable = types
	walker.InnerPrefix = "prs_"
	inner, _, unsupported := walker.Compile()
	if unsupported {
		return "", true
	}
	items := walker.ContextItems.liveIn(inner)
	return strings.Join(append(items, inner), "\n"), false
}

func TestParseEmitter_NonEnvelopedUnions(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	boolRT := &reflection.RunType{ID: "bool", Kind: reflection.KindBoolean}
	nullRT := &reflection.RunType{ID: "null", Kind: reflection.KindNull}
	litA := &reflection.RunType{ID: "litA", Kind: reflection.KindLiteral, Literal: "a"}
	litB := &reflection.RunType{ID: "litB", Kind: reflection.KindLiteral, Literal: "b"}
	emailRT := &reflection.RunType{
		ID:               "email",
		Kind:             reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"minLength": float64(3)}},
	}

	pKindA := makeProp("pKindA", "kind", "litA", false)
	pKindB := makeProp("pKindB", "kind", "litB", false)
	pX := makeProp("pX", "x", "num", false)
	pY := makeProp("pY", "y", "str", false)
	pOptA := makeProp("pOptA", "a", "str", true)
	pOptB := makeProp("pOptB", "b", "num", true)

	objDiscA := &reflection.RunType{ID: "objDiscA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindA"), makeRef("pX")}}
	objDiscB := &reflection.RunType{ID: "objDiscB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindB"), makeRef("pY")}}
	objOptA := &reflection.RunType{ID: "objOptA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pOptA")}}
	objOptB := &reflection.RunType{ID: "objOptB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pOptB")}}

	uStrNum := &reflection.RunType{ID: "uStrNum", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("num")}}
	uLits := &reflection.RunType{ID: "uLits", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("litA"), makeRef("litB")}}
	uEmailNum := &reflection.RunType{ID: "uEmailNum", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("email"), makeRef("num")}}
	uDiscObj := &reflection.RunType{ID: "uDiscObj", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objDiscA"), makeRef("objDiscB")}}
	uWeakObj := &reflection.RunType{ID: "uWeakObj", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objOptA"), makeRef("objOptB")}}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "bool": boolRT, "null": nullRT,
		"litA": litA, "litB": litB, "email": emailRT,
		"pKindA": pKindA, "pKindB": pKindB, "pX": pX, "pY": pY, "pOptA": pOptA, "pOptB": pOptB,
		"objDiscA": objDiscA, "objDiscB": objDiscB, "objOptA": objOptA, "objOptB": objOptB,
		"uStrNum": uStrNum, "uLits": uLits, "uEmailNum": uEmailNum, "uDiscObj": uDiscObj, "uWeakObj": uWeakObj,
	}

	t.Run("atomic string | number avoids envelope and uses direct string guard", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uStrNum, types, false)
		if unsupported {
			t.Fatal("expected string | number union to be supported")
		}
		for _, want := range []string{
			"typeof v === 'string'",
			"typeof v === 'number'",
			"Number.isFinite(",
			"utl.invalid('union')",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "v[0]") {
			t.Errorf("non-enveloped union must not read v[0]:\n%s", code)
		}
	})

	t.Run("literal union needs no try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uLits, types, false)
		if unsupported {
			t.Fatal("expected literal union to be supported")
		}
		for _, want := range []string{"v === 'a'", "v === 'b'", "utl.invalid('union')"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "try {") {
			t.Errorf("plain literal union should not emit try/catch:\n%s", code)
		}
	})

	t.Run("formatted string union catches parse validation error and rethrows decode errors", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uEmailNum, types, false)
		if unsupported {
			t.Fatal("expected formatted string union to be supported")
		}
		for _, want := range []string{
			"typeof v === 'string'",
			"utl.invalid('stringFormat')",
			"utl.isInvalid(",
			"utl.invalid('union')",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("discriminated object union dispatches via switch with no try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uDiscObj, types, false)
		if unsupported {
			t.Fatal("expected discriminated object union to be supported")
		}
		for _, want := range []string{
			"switch (v.kind)",
			"case 'a':",
			"case 'b':",
			"default: throw utl.invalid('union')",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "try {") {
			t.Errorf("pure discriminated object union should not emit try/catch:\n%s", code)
		}
	})

	t.Run("all-optional object union emits looseCheckGate", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uWeakObj, types, false)
		if unsupported {
			t.Fatal("expected all-optional object union to be supported")
		}
		for _, want := range []string{
			"'a' in v",
			"'b' in v",
			"Object.keys(v).length === 0",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})
}

func TestParseEmitter_EnvelopedUnions(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	dateRT := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	bigintRT := &reflection.RunType{ID: "bigint", Kind: reflection.KindBigInt}
	undefRT := &reflection.RunType{ID: "undef", Kind: reflection.KindUndefined}
	litA := &reflection.RunType{ID: "litA", Kind: reflection.KindLiteral, Literal: "a"}
	litB := &reflection.RunType{ID: "litB", Kind: reflection.KindLiteral, Literal: "b"}

	pKindA := makeProp("pKindA", "kind", "litA", false)
	pKindB := makeProp("pKindB", "kind", "litB", false)
	pDataDate := makeProp("pDataDate", "data", "date", false)
	pDataBig := makeProp("pDataBig", "data", "bigint", false)
	pName := makeProp("pName", "name", "str", false)

	objA := &reflection.RunType{ID: "objA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindA"), makeRef("pDataDate")}}
	objB := &reflection.RunType{ID: "objB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindB"), makeRef("pDataBig")}}
	objUser := &reflection.RunType{ID: "objUser", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pName"), makeRef("pDataDate")}}
	objSubA := &reflection.RunType{ID: "objSubA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pDataDate")}}
	objSubB := &reflection.RunType{ID: "objSubB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pDataBig")}}

	uDateBig := &reflection.RunType{ID: "uDateBig", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("date"), makeRef("bigint")}}
	uStrUndef := &reflection.RunType{ID: "uStrUndef", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("undef")}}
	uMixed := &reflection.RunType{ID: "uMixed", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("date"), makeRef("objUser"), makeRef("bigint")}}
	uSubWrapDisc := &reflection.RunType{ID: "uSubWrapDisc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objA"), makeRef("objB")}}
	uSubWrapNoDisc := &reflection.RunType{ID: "uSubWrapNoDisc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objSubA"), makeRef("objSubB")}}

	types := map[string]*reflection.RunType{
		"str": strRT, "date": dateRT, "bigint": bigintRT, "undef": undefRT,
		"litA": litA, "litB": litB,
		"pKindA": pKindA, "pKindB": pKindB, "pDataDate": pDataDate, "pDataBig": pDataBig, "pName": pName,
		"objA": objA, "objB": objB, "objUser": objUser, "objSubA": objSubA, "objSubB": objSubB,
		"uDateBig": uDateBig, "uStrUndef": uStrUndef, "uMixed": uMixed,
		"uSubWrapDisc": uSubWrapDisc, "uSubWrapNoDisc": uSubWrapNoDisc,
	}

	t.Run("Date | bigint checks envelope and switches directly by index", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uDateBig, types, false)
		if unsupported {
			t.Fatal("expected Date | bigint union to be supported")
		}
		for _, want := range []string{
			"const fuDecErr = '[mion] Can not json decode union: invalid union index '",
			"if (!Array.isArray(v) || v.length !== 2) throw new Error(fuDecErr + v);",
			"switch (",
			"case 0:",
			"case 1:",
			"default: throw new Error(fuDecErr + idx0);",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("string | undefined is enveloped", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uStrUndef, types, false)
		if unsupported {
			t.Fatal("expected string | undefined union to be supported")
		}
		for _, want := range []string{"if (!Array.isArray(v) || v.length !== 2) throw new Error(fuDecErr + v);", "case 0:", "case 1:"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("mixed Date | User | bigint routes object under case -1 and guards plain object", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uMixed, types, false)
		if unsupported {
			t.Fatal("expected mixed union to be supported")
		}
		for _, want := range []string{
			"case -1:",
			"utl.invalid('object')",
			"case 0:",
			"case 2:",
			"default: throw new Error(fuDecErr + idx0);",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("sub-wrapped discriminated merged prop unwraps into shallow copy and verifies subIdx", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uSubWrapDisc, types, false)
		if unsupported {
			t.Fatal("expected sub-wrapped discriminated union to be supported")
		}
		for _, want := range []string{
			"case -1:",
			"= {...",
			"Number.isInteger(",
			"switch (",
			"case 'a':",
			"case 'b':",
			"=== -1 ||",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("sub-wrapped non-discriminated merged prop gates each member by its subIdx", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uSubWrapNoDisc, types, false)
		if unsupported {
			t.Fatal("expected sub-wrapped non-discriminated union to be supported")
		}
		for _, want := range []string{
			"case -1:",
			"= {...",
			"=== 0)",
			"=== 1)",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})
}

func TestParseEmitter_CheckUnionUnknownsAndStripping(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	symRT := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	fnRT := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	litA := &reflection.RunType{ID: "litA", Kind: reflection.KindLiteral, Literal: "a"}
	litB := &reflection.RunType{ID: "litB", Kind: reflection.KindLiteral, Literal: "b"}

	pA := makeProp("pA", "a", "str", false)
	pB := makeProp("pB", "b", "num", false)
	pKindA := makeProp("pKindA", "kind", "litA", false)
	pKindB := makeProp("pKindB", "kind", "litB", false)

	objA := &reflection.RunType{ID: "objA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pA")}}
	objB := &reflection.RunType{ID: "objB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pB")}}
	objDiscA := &reflection.RunType{ID: "objDiscA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindA"), makeRef("pA")}}
	objDiscB := &reflection.RunType{ID: "objDiscB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindB"), makeRef("pB")}}

	uTwoObj := &reflection.RunType{ID: "uTwoObj", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objA"), makeRef("objB")}}
	uDiscTwoObj := &reflection.RunType{ID: "uDiscTwoObj", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objDiscA"), makeRef("objDiscB")}}
	uOneObj := &reflection.RunType{ID: "uOneObj", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objA"), makeRef("num")}}
	uEmpty := &reflection.RunType{ID: "uEmpty", Kind: reflection.KindUnion}
	uAllStripped := &reflection.RunType{ID: "uAllStripped", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("sym"), makeRef("fn")}}
	uPartialStrip := &reflection.RunType{ID: "uPartialStrip", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("date"), makeRef("sym")}}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "date": dateRT, "sym": symRT, "fn": fnRT, "litA": litA, "litB": litB,
		"pA": pA, "pB": pB, "pKindA": pKindA, "pKindB": pKindB,
		"objA": objA, "objB": objB, "objDiscA": objDiscA, "objDiscB": objDiscB,
		"uTwoObj": uTwoObj, "uDiscTwoObj": uDiscTwoObj, "uOneObj": uOneObj,
		"uEmpty": uEmpty, "uAllStripped": uAllStripped, "uPartialStrip": uPartialStrip,
	}

	t.Run("parseCloneUnionKeys rejects undeclared keys on >=2 key-bearing members", func(t *testing.T) {
		for _, rt := range []*reflection.RunType{uTwoObj, uDiscTwoObj} {
			code, unsupported := compileParseWithEmitter(t, rt, types, ParseUnionKeysEmitter{})
			if unsupported {
				t.Fatalf("%s: expected supported", rt.ID)
			}
			if !strings.Contains(code, "utl.invalid('union')") {
				t.Errorf("%s: want union utl.invalid for unknown member keys in:\n%s", rt.ID, code)
			}
			if !strings.Contains(code, "hUKFA") || !strings.Contains(code, "cntEK") {
				t.Errorf("%s: want unknown-key helpers (hUKFA/cntEK) in:\n%s", rt.ID, code)
			}
		}
	})

	t.Run("parseCloneUnionKeys skips key assertion when fewer than 2 key-bearing members", func(t *testing.T) {
		code, unsupported := compileParseWithEmitter(t, uOneObj, types, ParseUnionKeysEmitter{})
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "hUKFA") || strings.Contains(code, "cntEK") {
			t.Errorf("single key-bearing member must not emit unknown-key helpers:\n%s", code)
		}
	})

	t.Run("empty and all-stripped unions are unsupported", func(t *testing.T) {
		for _, rt := range []*reflection.RunType{uEmpty, uAllStripped} {
			_, _, unsupported, _, _ := compileParseGraph(t, rt, types, false)
			if !unsupported {
				t.Errorf("%s: expected IsUnsupported=true", rt.ID)
			}
		}
	})

	t.Run("partially stripped union keeps surviving Date member", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uPartialStrip, types, false)
		if unsupported {
			t.Fatal("expected Date | symbol to remain supported after stripping symbol")
		}
		if !strings.Contains(code, "new Date(") {
			t.Errorf("want Date parse in:\n%s", code)
		}
	})

	t.Run("mixed atomic + discriminated object union breaks to outer label without default", func(t *testing.T) {
		uMixedDisc := &reflection.RunType{
			ID:       "uMixedDisc",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{makeRef("str"), makeRef("objDiscA"), makeRef("objDiscB")},
		}
		types["uMixedDisc"] = uMixedDisc
		code, _, unsupported, _, _ := compileParseGraph(t, uMixedDisc, types, false)
		if unsupported {
			t.Fatal("expected mixed atomic + discriminated union to be supported")
		}
		for _, want := range []string{"typeof v === 'string'", "switch (v.kind)", "break u0;"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "default: throw utl.invalid('union');") {
			t.Errorf("mixed atomic + discriminated switch should fall through to outer block instead of emitting default:\n%s", code)
		}
	})

	t.Run("optional sub-wrapped merged prop guards unwrap with presence test", func(t *testing.T) {
		bigintRT := &reflection.RunType{ID: "bigint", Kind: reflection.KindBigInt}
		pOptDate := makeProp("pOptDate", "data", "date", true)
		pOptBig := makeProp("pOptBig", "data", "bigint", true)
		objOptDate := &reflection.RunType{ID: "objOptDate", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindA"), makeRef("pOptDate")}}
		objOptBig := &reflection.RunType{ID: "objOptBig", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindB"), makeRef("pOptBig")}}
		uOptSub := &reflection.RunType{ID: "uOptSub", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objOptDate"), makeRef("objOptBig")}}
		types["bigint"] = bigintRT
		types["pOptDate"] = pOptDate
		types["pOptBig"] = pOptBig
		types["objOptDate"] = objOptDate
		types["objOptBig"] = objOptBig
		types["uOptSub"] = uOptSub

		code, _, unsupported, _, _ := compileParseGraph(t, uOptSub, types, false)
		if unsupported {
			t.Fatal("expected optional sub-wrapped union to be supported")
		}
		for _, want := range []string{"= {...", ".data !== undefined)", "Number.isInteger("} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("parseCloneUnionKeys checks enveloped object and named class arms", func(t *testing.T) {
		clsItem := &reflection.RunType{
			ID:       "clsItem",
			TypeName: "TagItem",
			Kind:     reflection.KindClass,
			SubKind:  reflection.SubKindNone,
			Children: []*reflection.RunType{makeRef("pA")},
		}
		uClassObj := &reflection.RunType{
			ID:       "uClassObj",
			Kind:     reflection.KindUnion,
			Children: []*reflection.RunType{makeRef("clsItem"), makeRef("objB")},
		}
		types["clsItem"] = clsItem
		types["uClassObj"] = uClassObj

		code, unsupported := compileParseWithEmitter(t, uClassObj, types, ParseUnionKeysEmitter{})
		if unsupported {
			t.Fatal("expected class | object union to be supported")
		}
		for _, want := range []string{
			"case -1:",
			"case 0:",
			".serialize)",
			"utl.invalid('union')",
			"hUKFA",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})
}

func compileParseTypedAndUntyped(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, emitter Emitter, familyTag string) (jsCode, tsCode string) {
	t.Helper()
	run := func(typed bool) string {
		walker := NewWalker(root, familyTag+"_"+root.ID, emitter)
		walker.RefTable = types
		walker.InnerPrefix = familyTag + "_"
		walker.FamilyTag = familyTag
		walker.Typed = typed
		inner, _, unsupported := walker.Compile()
		if unsupported {
			t.Fatalf("%s (typed=%v): unexpected unsupported", root.ID, typed)
		}
		items := walker.ContextItems.liveIn(inner)
		return strings.Join(append(items, inner), "\n")
	}
	return run(false), run(true)
}

func TestParseEmitter_SharedShapeGrouping(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}

	emailRT := &reflection.RunType{
		ID:               "email",
		Kind:             reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "email", Params: map[string]any{"emailRfc": "ascii"}},
	}
	uuidRT := &reflection.RunType{
		ID:               "uuid",
		Kind:             reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "uuid", Params: map[string]any{"version": "4"}},
	}
	gt18RT := &reflection.RunType{
		ID:               "gt18",
		Kind:             reflection.KindNumber,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"gt": float64(18)}},
	}
	gt21RT := &reflection.RunType{
		ID:               "gt21",
		Kind:             reflection.KindNumber,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"gt": float64(21)}},
	}
	gt18OverrideRT := &reflection.RunType{
		ID:               "gt18ov",
		Kind:             reflection.KindNumber,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"gt": float64(18)}},
		Overrides:        map[string]string{"parseClone": "cfn_custom"},
	}

	pAge18 := makeProp("pAge18", "age", "gt18", false)
	pAge21 := makeProp("pAge21", "age", "gt21", false)
	pAge18Opt := makeProp("pAge18Opt", "age", "gt18", true)
	pAge21Opt := makeProp("pAge21Opt", "age", "gt21", true)
	pAge18Ov := makeProp("pAge18Ov", "age", "gt18ov", false)
	pDate := makeProp("pDate", "d", "date", false)
	pName := makeProp("pName", "name", "str", false)

	objAge18 := &reflection.RunType{ID: "objAge18", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pAge18")}}
	objAge21 := &reflection.RunType{ID: "objAge21", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pAge21")}}
	objAge18Opt := &reflection.RunType{ID: "objAge18Opt", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pAge18Opt")}}
	objAge21Opt := &reflection.RunType{ID: "objAge21Opt", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pAge21Opt")}}
	objAge18Ov := &reflection.RunType{ID: "objAge18Ov", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pAge18Ov")}}
	objDate18 := &reflection.RunType{ID: "objDate18", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pDate"), makeRef("pAge18")}}
	objDate21 := &reflection.RunType{ID: "objDate21", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pDate"), makeRef("pAge21")}}
	objName := &reflection.RunType{ID: "objName", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pName")}}
	objPat18 := &reflection.RunType{
		ID:       "objPat18",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pAge18")},
		SchemaChecks: reflection.SchemaChecks{
			PatternProps: []*reflection.PatternPropCheck{{Source: "^x_", Value: makeRef("str")}},
		},
	}

	uEmailUUID := &reflection.RunType{ID: "uEmailUUID", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("email"), makeRef("uuid")}}
	uNumFmt := &reflection.RunType{ID: "uNumFmt", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("gt18"), makeRef("gt21")}}
	uEmailNumUUID := &reflection.RunType{ID: "uEmailNumUUID", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("email"), makeRef("num"), makeRef("uuid")}}
	uObjAge := &reflection.RunType{ID: "uObjAge", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objAge18"), makeRef("objAge21")}}
	uObjAgeOpt := &reflection.RunType{ID: "uObjAgeOpt", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objAge18Opt"), makeRef("objAge21Opt")}}
	uObjDateAge := &reflection.RunType{ID: "uObjDateAge", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objDate18"), makeRef("objDate21")}}
	uObjMixed := &reflection.RunType{ID: "uObjMixed", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objAge18"), makeRef("objAge21"), makeRef("objName")}}
	uObjOverride := &reflection.RunType{ID: "uObjOverride", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objAge18Ov"), makeRef("objAge21")}}
	uObjDiffOpt := &reflection.RunType{ID: "uObjDiffOpt", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objAge18"), makeRef("objAge21Opt")}}
	uObjPat := &reflection.RunType{ID: "uObjPat", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objPat18"), makeRef("objAge21")}}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "date": dateRT,
		"email": emailRT, "uuid": uuidRT, "gt18": gt18RT, "gt21": gt21RT, "gt18ov": gt18OverrideRT,
		"pAge18": pAge18, "pAge21": pAge21, "pAge18Opt": pAge18Opt, "pAge21Opt": pAge21Opt, "pAge18Ov": pAge18Ov,
		"pDate": pDate, "pName": pName,
		"objAge18": objAge18, "objAge21": objAge21, "objAge18Opt": objAge18Opt, "objAge21Opt": objAge21Opt,
		"objAge18Ov": objAge18Ov, "objDate18": objDate18, "objDate21": objDate21, "objName": objName, "objPat18": objPat18,
		"uEmailUUID": uEmailUUID, "uNumFmt": uNumFmt, "uEmailNumUUID": uEmailNumUUID,
		"uObjAge": uObjAge, "uObjAgeOpt": uObjAgeOpt, "uObjDateAge": uObjDateAge,
		"uObjMixed": uObjMixed, "uObjOverride": uObjOverride, "uObjDiffOpt": uObjDiffOpt, "uObjPat": uObjPat,
	}

	t.Run("scalar TF.Email | TF.UUID emits one typeof guard and combined check without try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uEmailUUID, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "try {") {
			t.Errorf("grouped scalar union must not emit try/catch:\n%s", code)
		}
		if strings.Count(code, "typeof v === 'string'") != 1 {
			t.Errorf("want single typeof string guard:\n%s", code)
		}
		if !strings.Contains(code, " || ") || !strings.Contains(code, "utl.invalid('union')") {
			t.Errorf("want combined format disjunction and union error:\n%s", code)
		}
	})

	t.Run("scalar TF.Number<{gt:18}> | TF.Number<{gt:21}> emits one number guard and combined check without try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uNumFmt, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "try {") {
			t.Errorf("grouped number format union must not emit try/catch:\n%s", code)
		}
		if strings.Count(code, "typeof v === 'number' && Number.isFinite(v)") != 1 {
			t.Errorf("want single finite number guard:\n%s", code)
		}
		for _, want := range []string{"v > 18", "v > 21", " || ", "utl.invalid('union')"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("scalar TF.Email | number | TF.UUID groups disjoint string arms without try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uEmailNumUUID, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Count(code, "typeof v === 'string'") != 1 {
			t.Errorf("want single typeof string guard across disjoint number arm:\n%s", code)
		}
		if !strings.Contains(code, " || ") {
			t.Errorf("want combined string format disjunction:\n%s", code)
		}
	})

	t.Run("object {age: gt18} | {age: gt21} emits one clone and combined check without try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uObjAge, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "try {") {
			t.Errorf("solo shared-shape object group must not emit try/catch:\n%s", code)
		}
		if strings.Count(code, "Number.isFinite(") != 1 {
			t.Errorf("want single base number check:\n%s", code)
		}
		if strings.Count(code, "{age:") != 1 {
			t.Errorf("want single object clone:\n%s", code)
		}
		for _, want := range []string{".age > 18", ".age > 21", " || ", "utl.invalid('union')"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("enveloped {d: Date, age: gt18} | {d: Date, age: gt21} decodes Date once without try/catch", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uObjDateAge, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "try {") {
			t.Errorf("solo enveloped shared-shape object group must not emit try/catch:\n%s", code)
		}
		if strings.Count(code, "new Date(") != 1 {
			t.Errorf("want single Date decode:\n%s", code)
		}
		for _, want := range []string{".age > 18", ".age > 21", " || "} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})

	t.Run("optional formatted object group guards predicate on property presence", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uObjAgeOpt, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "try {") {
			t.Errorf("solo optional shared-shape object group must not emit try/catch:\n%s", code)
		}
		if !strings.Contains(code, ".age !== undefined") || !strings.Contains(code, ".age > 18") || !strings.Contains(code, ".age > 21") {
			t.Errorf("want optional presence guard and combined format checks:\n%s", code)
		}
	})

	t.Run("mixed object union wraps group in one try/catch and leaves distinct arm separate", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uObjMixed, types, false)
		if unsupported {
			t.Fatal("expected supported")
		}
		if got := strings.Count(code, "try {"); got != 2 {
			t.Errorf("want 2 try/catch blocks (1 for 2-arm group + 1 for distinct arm), got %d:\n%s", got, code)
		}
		if strings.Count(code, "Number.isFinite(") != 1 {
			t.Errorf("want single base number check for grouped arms:\n%s", code)
		}
	})

	t.Run("overrideParse, PatternProps, and differing optionality fall back without mis-grouping", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			rt   *reflection.RunType
		}{
			{"overrideParse", uObjOverride},
			{"different optionality", uObjDiffOpt},
			{"PatternProps", uObjPat},
		} {
			code, _, unsupported, _, _ := compileParseGraph(t, tc.rt, types, false)
			if unsupported {
				t.Fatalf("%s: expected supported", tc.name)
			}
			if got := strings.Count(code, "try {"); got != 2 {
				t.Errorf("%s: want 2 per-arm try/catch blocks (not grouped), got %d:\n%s", tc.name, got, code)
			}
		}
	})

	t.Run("checkUnknowns and checkUnionUnknowns emit single key check for grouped objects", func(t *testing.T) {
		strictCode, unsupported := compileParseWithEmitter(t, uObjAge, types, ParseStrictEmitter{})
		if unsupported {
			t.Fatal("strict: expected supported")
		}
		if strings.Contains(strictCode, "try {") || !strings.Contains(strictCode, "utl.invalid('never')") {
			t.Errorf("strict grouped union want single unknown-key check and no try/catch:\n%s", strictCode)
		}

		ukCode, unsupported := compileParseWithEmitter(t, uObjAge, types, ParseUnionKeysEmitter{})
		if unsupported {
			t.Fatal("unionKeys: expected supported")
		}
		if strings.Contains(ukCode, "try {") || !strings.Contains(ukCode, "hUKFA") {
			t.Errorf("unionKeys grouped union want single union-key check and no try/catch:\n%s", ukCode)
		}
	})

	t.Run("parseMutate uses clone mode for group when more arms follow", func(t *testing.T) {
		code, unsupported := compileParseWithEmitter(t, uObjMixed, types, ParseEmitter{strategy: parseStrategyMutate})
		if unsupported {
			t.Fatal("expected supported")
		}
		if !strings.Contains(code, "const r0 = {};") {
			t.Errorf("mixed mutate group must clone instead of mutating srcVar in place:\n%s", code)
		}
	})

	t.Run("parseCompact groups shared-shape object arms", func(t *testing.T) {
		code, unsupported := compileParseWithEmitter(t, uObjAge, types, ParseEmitter{strategy: parseStrategyCompact})
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Contains(code, "try {") {
			t.Errorf("compact solo shared-shape group must not emit try/catch:\n%s", code)
		}
		if strings.Count(code, "Number.isFinite(") != 1 {
			t.Errorf("want single base number check in compact mode:\n%s", code)
		}
	})

	t.Run("emitMode ts preserves T_<id> typing and JsText strip parity", func(t *testing.T) {
		jsCode, tsCode := compileParseTypedAndUntyped(t, uObjAge, types, ParseEmitter{}, "prs")
		if !strings.Contains(tsCode, ": T_objAge18") {
			t.Errorf("want : T_objAge18 type annotation in typed output:\n%s", tsCode)
		}
		if JsText(tsCode) != jsCode {
			t.Errorf("JsText(tsCode) != jsCode\n--- JsText ---\n%s\n--- jsCode ---\n%s", JsText(tsCode), jsCode)
		}
	})
}

func TestBaseShapeKeyAndPostConstraint_EveryKindHasARow(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	propA := makeProp("propA", "a", "str", false)
	tupSlot := &reflection.RunType{ID: "tupSlot", Kind: reflection.KindTupleMember, Child: makeRef("str")}
	types := map[string]*reflection.RunType{"str": strRT, "propA": propA, "tupSlot": tupSlot}

	type kindExpect struct {
		rt             *reflection.RunType
		wantGroupable  bool
		wantPredAccept bool
	}
	cases := map[reflection.ReflectionKind]kindExpect{
		reflection.KindNever:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindNever}, wantGroupable: false, wantPredAccept: false},
		reflection.KindAny:               {rt: &reflection.RunType{ID: "k", Kind: reflection.KindAny}, wantGroupable: true, wantPredAccept: true},
		reflection.KindUnknown:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindUnknown}, wantGroupable: true, wantPredAccept: true},
		reflection.KindVoid:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindVoid}, wantGroupable: true, wantPredAccept: true},
		reflection.KindObject:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindObject}, wantGroupable: true, wantPredAccept: true},
		reflection.KindString:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindString}, wantGroupable: true, wantPredAccept: true},
		reflection.KindNumber:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindNumber}, wantGroupable: true, wantPredAccept: true},
		reflection.KindBoolean:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindBoolean}, wantGroupable: true, wantPredAccept: true},
		reflection.KindSymbol:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindSymbol}, wantGroupable: false, wantPredAccept: false},
		reflection.KindBigInt:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindBigInt}, wantGroupable: true, wantPredAccept: true},
		reflection.KindNull:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindNull}, wantGroupable: true, wantPredAccept: true},
		reflection.KindUndefined:         {rt: &reflection.RunType{ID: "k", Kind: reflection.KindUndefined}, wantGroupable: true, wantPredAccept: true},
		reflection.KindRegexp:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindRegexp}, wantGroupable: false, wantPredAccept: false},
		reflection.KindLiteral:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindLiteral, Literal: "x"}, wantGroupable: true, wantPredAccept: true},
		reflection.KindTemplateLiteral:   {rt: &reflection.RunType{ID: "k", Kind: reflection.KindTemplateLiteral}, wantGroupable: true, wantPredAccept: true},
		reflection.KindProperty:          {rt: propA, wantGroupable: false, wantPredAccept: false},
		reflection.KindMethod:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindMethod}, wantGroupable: false, wantPredAccept: false},
		reflection.KindFunction:          {rt: &reflection.RunType{ID: "k", Kind: reflection.KindFunction}, wantGroupable: false, wantPredAccept: false},
		reflection.KindParameter:         {rt: &reflection.RunType{ID: "k", Kind: reflection.KindParameter}, wantGroupable: false, wantPredAccept: false},
		reflection.KindPromise:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindPromise, Child: makeRef("str")}, wantGroupable: false, wantPredAccept: false},
		reflection.KindClass:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, wantGroupable: true, wantPredAccept: true},
		reflection.KindTypeParameter:     {rt: &reflection.RunType{ID: "k", Kind: reflection.KindTypeParameter}, wantGroupable: false, wantPredAccept: false},
		reflection.KindEnum:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindEnum, Values: []any{"a", "b"}}, wantGroupable: true, wantPredAccept: true},
		reflection.KindUnion:             {rt: &reflection.RunType{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str")}}, wantGroupable: true, wantPredAccept: true},
		reflection.KindIntersection:      {rt: &reflection.RunType{ID: "k", Kind: reflection.KindIntersection}, wantGroupable: false, wantPredAccept: false},
		reflection.KindArray:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindArray, Child: makeRef("str")}, wantGroupable: true, wantPredAccept: true},
		reflection.KindTuple:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tupSlot")}}, wantGroupable: true, wantPredAccept: true},
		reflection.KindTupleMember:       {rt: tupSlot, wantGroupable: false, wantPredAccept: false},
		reflection.KindEnumMember:        {rt: &reflection.RunType{ID: "k", Kind: reflection.KindEnumMember}, wantGroupable: false, wantPredAccept: false},
		reflection.KindRest:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindRest}, wantGroupable: false, wantPredAccept: false},
		reflection.KindObjectLiteral:     {rt: &reflection.RunType{ID: "k", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("propA")}}, wantGroupable: true, wantPredAccept: true},
		reflection.KindIndexSignature:    {rt: &reflection.RunType{ID: "k", Kind: reflection.KindIndexSignature}, wantGroupable: false, wantPredAccept: false},
		reflection.KindPropertySignature: {rt: &reflection.RunType{ID: "k", Kind: reflection.KindPropertySignature}, wantGroupable: false, wantPredAccept: false},
		reflection.KindMethodSignature:   {rt: &reflection.RunType{ID: "k", Kind: reflection.KindMethodSignature}, wantGroupable: false, wantPredAccept: false},
		reflection.KindInfer:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindInfer}, wantGroupable: false, wantPredAccept: false},
		reflection.KindCallSignature:     {rt: &reflection.RunType{ID: "k", Kind: reflection.KindCallSignature}, wantGroupable: false, wantPredAccept: false},
	}

	walker := NewWalker(strRT, "prs_str", ParseEmitter{})
	walker.RefTable = types
	ctx := &EmitContext{walker: walker, Vλl: "v"}

	for kind := reflection.KindNever; kind <= reflection.KindCallSignature; kind++ {
		tc, exists := cases[kind]
		if !exists {
			t.Errorf("ReflectionKind(%d) missing from TestBaseShapeKeyAndPostConstraint_EveryKindHasARow", kind)
			continue
		}
		_, gotGroupable := baseShapeKey(tc.rt, ctx)
		if gotGroupable != tc.wantGroupable {
			t.Errorf("kind %d: baseShapeKey ok=%v, want %v", kind, gotGroupable, tc.wantGroupable)
		}
		_, gotPredAccept := emitPostConstraintPredicate(tc.rt, ctx, "v")
		if gotPredAccept != tc.wantPredAccept {
			t.Errorf("kind %d: emitPostConstraintPredicate ok=%v, want %v", kind, gotPredAccept, tc.wantPredAccept)
		}
	}
}
