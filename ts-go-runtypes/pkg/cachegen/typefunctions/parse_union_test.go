package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseWithEmitter(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, emitter Emitter) (string, bool) {
	t.Helper()
	walker := NewWalker(root, "prs_"+root.ID, emitter)
	walker.RefTable = types
	walker.InnerPrefix = "prs_"
	compiled := compileText(walker)
	if compiled.unsupported {
		return "", true
	}
	return compiled.lineList().js, false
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
			"utl.invalid('union',",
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
		for _, want := range []string{"v === 'a'", "v === 'b'", "utl.invalid('union',"} {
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
			"utl.invalid('stringFormat',",
			"utl.isInvalid(",
			"utl.invalid('union',",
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
			"default: throw utl.invalid('union',",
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

func TestParseEmitter_PairedAndBareUnions(t *testing.T) {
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
	recBig := &reflection.RunType{ID: "recBig", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("bigint")}}}
	uMixed := &reflection.RunType{ID: "uMixed", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("date"), makeRef("objUser"), makeRef("bigint"), makeRef("recBig")}}
	uSubWrapDisc := &reflection.RunType{ID: "uSubWrapDisc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objA"), makeRef("objB")}}
	uSubWrapNoDisc := &reflection.RunType{ID: "uSubWrapNoDisc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objSubA"), makeRef("objSubB")}}

	types := map[string]*reflection.RunType{
		"str": strRT, "date": dateRT, "bigint": bigintRT, "undef": undefRT,
		"litA": litA, "litB": litB,
		"pKindA": pKindA, "pKindB": pKindB, "pDataDate": pDataDate, "pDataBig": pDataBig, "pName": pName,
		"objA": objA, "objB": objB, "objUser": objUser, "objSubA": objSubA, "objSubB": objSubB, "recBig": recBig,
		"uDateBig": uDateBig, "uStrUndef": uStrUndef, "uMixed": uMixed,
		"uSubWrapDisc": uSubWrapDisc, "uSubWrapNoDisc": uSubWrapNoDisc,
	}

	// Each row: the fragments the parse must hold, and those it must not.
	for _, row := range []struct {
		name    string
		union   *reflection.RunType
		want    []string
		notWant []string
	}{
		{"Date | bigint pairs both members, which write a string", uDateBig, []string{
			"if (!Array.isArray(v) || v.length !== 2) throw utl.invalid('union','$',utl.kindOf(v));",
			"case 0:", "case 1:",
			"default: throw utl.invalid(typeof idx0 === 'number' ? 'union' : 'number','$[0]',utl.kindOf(idx0));",
		}, []string{"if (typeof v === 'string')"}},
		{"string | undefined reads each member by its JSON kind", uStrUndef, []string{
			"if (typeof v === 'string') break", "if (v === null) {",
		}, []string{"Array.isArray(v)", "case "}},
		{"a record beside the merged object pairs every member, the merged one under case -1", uMixed, []string{
			"case -1:", "utl.invalid('object',", "case 0:", "case 2:", "case 3:",
			"default: throw utl.invalid(typeof idx0 === 'number' ? 'union' : 'number','$[0]',utl.kindOf(idx0));",
		}, nil},
		{"a discriminated merged prop picks its candidate by the discriminant, never a pair", uSubWrapDisc, []string{
			"switch (", "case 'a':", "case 'b':",
		}, []string{"Number.isInteger(", "case -1:"}},
		{"colliding candidates pair each one and gate each member by its candidate", uSubWrapNoDisc, []string{
			"Number.isInteger(", "=== 0)", "=== 1)",
		}, []string{"case -1:"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			code, _, unsupported, _, _ := compileParseGraph(t, row.union, types, false)
			if unsupported {
				t.Fatal("expected the union to be supported")
			}
			for _, want := range row.want {
				if !strings.Contains(code, want) {
					t.Errorf("want %q in:\n%s", want, code)
				}
			}
			for _, notWant := range row.notWant {
				if strings.Contains(code, notWant) {
					t.Errorf("want no %q in:\n%s", notWant, code)
				}
			}
		})
	}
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
			code, unsupported := compileParseWithEmitter(t, rt, types, ParseEmitter{keyCheck: keyCheckUnionMembers})
			if unsupported {
				t.Fatalf("%s: expected supported", rt.ID)
			}
			if !strings.Contains(code, "utl.invalid('union',") {
				t.Errorf("%s: want union utl.invalid for unknown member keys in:\n%s", rt.ID, code)
			}
			if !strings.Contains(code, "hUKFA") || !strings.Contains(code, "cntEK") {
				t.Errorf("%s: want unknown-key helpers (hUKFA/cntEK) in:\n%s", rt.ID, code)
			}
		}
	})

	t.Run("parseCloneUnionKeys skips key assertion when fewer than 2 key-bearing members", func(t *testing.T) {
		code, unsupported := compileParseWithEmitter(t, uOneObj, types, ParseEmitter{keyCheck: keyCheckUnionMembers})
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
		if strings.Contains(code, "default: throw utl.invalid('union',") {
			t.Errorf("mixed atomic + discriminated switch should fall through to outer block instead of emitting default:\n%s", code)
		}
	})

	t.Run("optional sub-wrapped merged prop guards unwrap with presence test", func(t *testing.T) {
		bigintRT := &reflection.RunType{ID: "bigint", Kind: reflection.KindBigInt}
		pOptDate := makeProp("pOptDate", "data", "date", true)
		pOptBig := makeProp("pOptBig", "data", "bigint", true)
		// No discriminant, and Date and bigint both write a string: the bigint candidate is the `[1, value]` pair.
		objOptDate := &reflection.RunType{ID: "objOptDate", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pOptDate")}}
		objOptBig := &reflection.RunType{ID: "objOptBig", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pOptBig")}}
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

	// The class may write any JSON kind, so beside the object both are pairs, the object under `-1`.
	t.Run("parseCloneUnionKeys checks the paired named class and object arms", func(t *testing.T) {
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

		code, unsupported := compileParseWithEmitter(t, uClassObj, types, ParseEmitter{keyCheck: keyCheckUnionMembers})
		if unsupported {
			t.Fatal("expected class | object union to be supported")
		}
		for _, want := range []string{
			"case 0:",
			"case -1:",
			".serialize)",
			"utl.invalid('union',",
			"hUKFA",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})
}

func compileParseTypedAndUntyped(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, emitter Emitter, familyTag string) (untyped, typed printedText) {
	t.Helper()
	run := func(typed bool) printedText {
		walker := NewWalker(root, familyTag+"_"+root.ID, emitter)
		walker.RefTable = types
		walker.InnerPrefix = familyTag + "_"
		walker.FamilyTag = familyTag
		walker.Typed = typed
		compiled := compileText(walker)
		if compiled.unsupported {
			t.Fatalf("%s (typed=%v): unexpected unsupported", root.ID, typed)
		}
		return compiled.lineList()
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
	uObjDateMixed := &reflection.RunType{ID: "uObjDateMixed", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objDate18"), makeRef("objDate21"), makeRef("objName")}}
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
		"uObjMixed": uObjMixed, "uObjDateMixed": uObjDateMixed, "uObjOverride": uObjOverride, "uObjDiffOpt": uObjDiffOpt, "uObjPat": uObjPat,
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
		if !strings.Contains(code, " || ") || !strings.Contains(code, "utl.invalid('union',") {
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
		if strings.Count(code, "if (Number.isFinite(v))") != 1 {
			t.Errorf("want single finite number guard:\n%s", code)
		}
		for _, want := range []string{"v > 18", "v > 21", " || ", "utl.invalid('union',"} {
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
		for _, want := range []string{".age > 18", ".age > 21", " || ", "utl.invalid('union',"} {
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
		strictCode, unsupported := compileParseWithEmitter(t, uObjAge, types, ParseEmitter{keyCheck: keyCheckAll})
		if unsupported {
			t.Fatal("strict: expected supported")
		}
		if strings.Contains(strictCode, "try {") || !strings.Contains(strictCode, "utl.invalid('never',") {
			t.Errorf("strict grouped union want single unknown-key check and no try/catch:\n%s", strictCode)
		}

		ukCode, unsupported := compileParseWithEmitter(t, uObjAge, types, ParseEmitter{keyCheck: keyCheckUnionMembers})
		if unsupported {
			t.Fatal("unionKeys: expected supported")
		}
		if strings.Contains(ukCode, "try {") || !strings.Contains(ukCode, "hUKFA") {
			t.Errorf("unionKeys grouped union want single union-key check and no try/catch:\n%s", ukCode)
		}
	})

	t.Run("parseMutate probes on clone then mutates srcVar in place when more arms follow", func(t *testing.T) {
		code, unsupported := compileParseWithEmitter(t, uObjDateMixed, types, ParseEmitter{strategy: parseStrategyMutate})
		if unsupported {
			t.Fatal("expected supported")
		}
		if !strings.Contains(code, "const r0 = {};") {
			t.Errorf("mixed mutate group must probe on a clone first:\n%s", code)
		}
		if !strings.Contains(code, "let el3 = v;") || !strings.Contains(code, "el3.d = ") {
			t.Errorf("mixed mutate group must mutate srcVar in place once probe passes:\n%s", code)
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

	t.Run("parseCompact does not group nested objects with different property slot order", func(t *testing.T) {
		propX18 := makeProp("pX18", "x", "gt18", false)
		propX21 := makeProp("pX21", "x", "gt21", false)
		propYStr := makeProp("pYStr", "y", "str", false)
		innerXY := &reflection.RunType{ID: "innerXY", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pX18"), makeRef("pYStr")}}
		innerYX := &reflection.RunType{ID: "innerYX", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pYStr"), makeRef("pX21")}}
		propInA := makeProp("pInA", "inner", "innerXY", false)
		propInB := makeProp("pInB", "inner", "innerYX", false)
		wrapA := &reflection.RunType{ID: "wrapA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pInA")}}
		wrapB := &reflection.RunType{ID: "wrapB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pInB")}}
		uCompactOrder := &reflection.RunType{ID: "uCompactOrder", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("wrapA"), makeRef("wrapB")}}
		localTypes := map[string]*reflection.RunType{
			"str": strRT, "gt18": gt18RT, "gt21": gt21RT,
			"pX18": propX18, "pX21": propX21, "pYStr": propYStr,
			"innerXY": innerXY, "innerYX": innerYX,
			"pInA": propInA, "pInB": propInB, "wrapA": wrapA, "wrapB": wrapB, "uCompactOrder": uCompactOrder,
		}
		code, unsupported := compileParseWithEmitter(t, uCompactOrder, localTypes, ParseEmitter{strategy: parseStrategyCompact})
		if unsupported {
			t.Fatal("expected supported")
		}
		if strings.Count(code, "try {") < 2 {
			t.Errorf("compact nested objects with differing slot order must not be grouped:\n%s", code)
		}
	})

	t.Run("non-contiguous scalar grouping stops on unknown or same-kind overrideParse", func(t *testing.T) {
		unknownRT := &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}
		uWithUnknown := &reflection.RunType{ID: "uWithUnk", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("email"), makeRef("unk"), makeRef("uuid")}}
		overrideStr := &reflection.RunType{ID: "ovStr", Kind: reflection.KindString, Overrides: map[string]string{"parseClone": "ov_hash"}}
		uWithOverride := &reflection.RunType{ID: "uWithOv", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("email"), makeRef("ovStr"), makeRef("uuid")}}
		localTypes := map[string]*reflection.RunType{
			"email": emailRT, "uuid": uuidRT, "unk": unknownRT, "ovStr": overrideStr,
			"uWithUnk": uWithUnknown, "uWithOv": uWithOverride,
		}

		unkCode, unsupported := compileParseWithEmitter(t, uWithUnknown, localTypes, ParseEmitter{})
		if unsupported {
			t.Fatal("uWithUnknown: expected supported")
		}
		if strings.Contains(unkCode, " || ") {
			t.Errorf("unknown between email and uuid must stop scalar grouping:\n%s", unkCode)
		}

		ovCode, unsupported := compileParseWithEmitter(t, uWithOverride, localTypes, ParseEmitter{})
		if unsupported {
			t.Fatal("uWithOverride: expected supported")
		}
		if strings.Contains(ovCode, " || ") {
			t.Errorf("same-kind overrideParse between email and uuid must stop scalar grouping:\n%s", ovCode)
		}
	})

	t.Run("non-scalar atomic grouping covers Array, Tuple, Set, and Map", func(t *testing.T) {
		arr18 := &reflection.RunType{ID: "arr18", Kind: reflection.KindArray, Child: makeRef("gt18")}
		arr21 := &reflection.RunType{ID: "arr21", Kind: reflection.KindArray, Child: makeRef("gt21")}
		uArr := &reflection.RunType{ID: "uArr", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("arr18"), makeRef("arr21")}}

		pos0, pos1, pos2 := 0, 1, 2
		tupReq18 := &reflection.RunType{ID: "tr18", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("gt18")}
		tupOptEmail := &reflection.RunType{ID: "toEm", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("email")}
		tupRestArr18 := &reflection.RunType{ID: "trest18", Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("gt18")}
		tupReq21 := &reflection.RunType{ID: "tr21", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("gt21")}
		tupOptUuid := &reflection.RunType{ID: "toUu", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("uuid")}
		tupRestArr21 := &reflection.RunType{ID: "trest21", Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("gt21")}
		tupA := &reflection.RunType{ID: "tupA", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tr18"), makeRef("toEm"), makeRef("trest18")}}
		tupB := &reflection.RunType{ID: "tupB", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tr21"), makeRef("toUu"), makeRef("trest21")}}
		uTup := &reflection.RunType{ID: "uTup", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("tupA"), makeRef("tupB")}}

		set18 := &reflection.RunType{ID: "set18", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{{ID: "tpS", Kind: reflection.KindTypeParameter, Child: makeRef("gt18")}}}
		map18 := &reflection.RunType{ID: "map18", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{
			{ID: "tpMK", Kind: reflection.KindTypeParameter, Child: makeRef("email")},
			{ID: "tpMV", Kind: reflection.KindTypeParameter, Child: makeRef("gt18")},
		}}
		pSet18 := makeProp("pSet18", "s", "set18", false)
		pMap18 := makeProp("pMap18", "m", "map18", false)
		objCollA := &reflection.RunType{ID: "objCollA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pSet18"), makeRef("pMap18"), makeRef("pAge18")}}
		objCollB := &reflection.RunType{ID: "objCollB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pSet18"), makeRef("pMap18"), makeRef("pAge21")}}
		uColl := &reflection.RunType{ID: "uColl", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objCollA"), makeRef("objCollB")}}

		localTypes := map[string]*reflection.RunType{
			"gt18": gt18RT, "gt21": gt21RT, "email": emailRT, "uuid": uuidRT,
			"pAge18": pAge18, "pAge21": pAge21,
			"arr18": arr18, "arr21": arr21, "uArr": uArr,
			"tr18": tupReq18, "toEm": tupOptEmail, "trest18": tupRestArr18,
			"tr21": tupReq21, "toUu": tupOptUuid, "trest21": tupRestArr21,
			"tupA": tupA, "tupB": tupB, "uTup": uTup,
			"set18": set18, "map18": map18,
			"pSet18": pSet18, "pMap18": pMap18,
			"objCollA": objCollA, "objCollB": objCollB, "uColl": uColl,
		}

		for _, tc := range []struct {
			name string
			root *reflection.RunType
		}{
			{"array", uArr},
			{"tuple", uTup},
			{"set+map object", uColl},
		} {
			code, unsupported := compileParseWithEmitter(t, tc.root, localTypes, ParseEmitter{})
			if unsupported {
				t.Fatalf("%s: expected supported", tc.name)
			}
			if strings.Contains(code, "try {") {
				t.Errorf("%s: solo shared-shape group must not emit try/catch:\n%s", tc.name, code)
			}
			if !strings.Contains(code, " || ") {
				t.Errorf("%s: want combined disjunction predicate:\n%s", tc.name, code)
			}
		}
	})

	t.Run("Contains and PropNames group cleanly without try/catch", func(t *testing.T) {
		arrContainsA := &reflection.RunType{
			ID: "arrCA", Kind: reflection.KindArray, Child: makeRef("num"),
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: makeRef("gt18"), Min: 1, Max: -1}}},
		}
		arrContainsB := &reflection.RunType{
			ID: "arrCB", Kind: reflection.KindArray, Child: makeRef("num"),
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: makeRef("gt21"), Min: 2, Max: 4}}},
		}
		uContains := &reflection.RunType{ID: "uContains", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("arrCA"), makeRef("arrCB")}}

		pPlain := makeProp("pPlain", "a", "str", false)
		objPNA := &reflection.RunType{ID: "objPNA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pPlain")}, SchemaChecks: reflection.SchemaChecks{PropNames: []*reflection.RunType{makeRef("email")}}}
		objPNB := &reflection.RunType{ID: "objPNB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pPlain")}, SchemaChecks: reflection.SchemaChecks{PropNames: []*reflection.RunType{makeRef("uuid")}}}
		uPropNames := &reflection.RunType{ID: "uPropNames", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objPNA"), makeRef("objPNB")}}

		localTypes := map[string]*reflection.RunType{
			"str": strRT, "num": numRT, "gt18": gt18RT, "gt21": gt21RT, "email": emailRT, "uuid": uuidRT,
			"arrCA": arrContainsA, "arrCB": arrContainsB, "uContains": uContains,
			"pPlain": pPlain, "objPNA": objPNA, "objPNB": objPNB, "uPropNames": uPropNames,
		}

		cCode, unsupported := compileParseWithEmitter(t, uContains, localTypes, ParseEmitter{})
		if unsupported || strings.Contains(cCode, "try {") || !strings.Contains(cCode, " || ") {
			t.Errorf("Contains group want no try/catch and combined disjunction:\n%s", cCode)
		}
		pnCode, unsupported := compileParseWithEmitter(t, uPropNames, localTypes, ParseEmitter{})
		if unsupported || strings.Contains(pnCode, "try {") || !strings.Contains(pnCode, " || ") {
			t.Errorf("PropNames group want no try/catch and combined disjunction:\n%s", pnCode)
		}
	})

	t.Run("unconstrained arm mixed with constrained arm omits predicate check", func(t *testing.T) {
		uScalarUnconstrained := &reflection.RunType{ID: "uScUnc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("email"), makeRef("str")}}
		pAgePlain := makeProp("pAgePlain", "age", "num", false)
		objAgePlain := &reflection.RunType{ID: "objAgePlain", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pAgePlain")}}
		uObjUnconstrained := &reflection.RunType{ID: "uObjUnc", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("objAge18"), makeRef("objAgePlain")}}
		localTypes := map[string]*reflection.RunType{
			"str": strRT, "num": numRT, "email": emailRT, "gt18": gt18RT,
			"pAge18": pAge18, "objAge18": objAge18, "pAgePlain": pAgePlain, "objAgePlain": objAgePlain,
			"uScUnc": uScalarUnconstrained, "uObjUnc": uObjUnconstrained,
		}

		scCode, unsupported := compileParseWithEmitter(t, uScalarUnconstrained, localTypes, ParseEmitter{})
		if unsupported || strings.Contains(scCode, "try {") || strings.Contains(scCode, " || ") {
			t.Errorf("unconstrained scalar group must collapse to base guard only:\n%s", scCode)
		}
		objCode, unsupported := compileParseWithEmitter(t, uObjUnconstrained, localTypes, ParseEmitter{})
		if unsupported || strings.Contains(objCode, "try {") || strings.Contains(objCode, "> 18") {
			t.Errorf("unconstrained object group must omit redundant format check:\n%s", objCode)
		}
	})

	t.Run("invalid format params inside grouped arm still emit CodeFMTInvalidParams", func(t *testing.T) {
		badNum := &reflection.RunType{
			ID: "badNum", Kind: reflection.KindNumber,
			FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"integer": true, "multipleOf": 0.5}},
		}
		uBad := &reflection.RunType{ID: "uBad", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("gt18"), makeRef("badNum")}}
		localTypes := map[string]*reflection.RunType{"gt18": gt18RT, "badNum": badNum, "uBad": uBad}

		walker := NewWalker(uBad, "prs_uBad", ParseEmitter{})
		walker.RefTable = localTypes
		walker.InnerPrefix = "prs_"
		var sink []diagnostics.Diagnostic
		walker.DiagSink = &sink
		compileText(walker)
		found := false
		for _, finding := range walker.findings {
			if finding.Code == diagnostics.CodeFMTInvalidParams {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected CodeFMTInvalidParams diagnostic for invalid params in grouped arm, got %v", walker.findings)
		}
	})

	t.Run("emitMode ts types the rebuild and writes the same JS", func(t *testing.T) {
		untyped, typed := compileParseTypedAndUntyped(t, uObjAge, types, ParseEmitter{}, "prs")
		if !strings.Contains(typed.ts, ": T_objAge18") {
			t.Errorf("want : T_objAge18 type annotation in typed output:\n%s", typed.ts)
		}
		if typed.js != untyped.js {
			t.Errorf("the typed tree prints other JS\n--- typed ---\n%s\n--- untyped ---\n%s", typed.js, untyped.js)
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
		wantWireGuard  bool
		wantDisjoint   bool
	}
	cases := map[reflection.ReflectionKind]kindExpect{
		reflection.KindNever:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindNever}, wantGroupable: false, wantPredAccept: false},
		reflection.KindAny:               {rt: &reflection.RunType{ID: "k", Kind: reflection.KindAny}, wantGroupable: true, wantPredAccept: true},
		reflection.KindUnknown:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindUnknown}, wantGroupable: true, wantPredAccept: true},
		reflection.KindVoid:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindVoid}, wantGroupable: true, wantPredAccept: true},
		reflection.KindObject:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindObject}, wantGroupable: true, wantPredAccept: true},
		reflection.KindString:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindString}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true, wantDisjoint: true},
		reflection.KindNumber:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindNumber}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true, wantDisjoint: true},
		reflection.KindBoolean:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindBoolean}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true, wantDisjoint: true},
		reflection.KindSymbol:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindSymbol}, wantGroupable: false, wantPredAccept: false},
		reflection.KindBigInt:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindBigInt}, wantGroupable: true, wantPredAccept: true},
		reflection.KindNull:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindNull}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true, wantDisjoint: true},
		reflection.KindUndefined:         {rt: &reflection.RunType{ID: "k", Kind: reflection.KindUndefined}, wantGroupable: true, wantPredAccept: true},
		reflection.KindRegexp:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindRegexp}, wantGroupable: false, wantPredAccept: false},
		reflection.KindLiteral:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindLiteral, Literal: "x"}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true},
		reflection.KindTemplateLiteral:   {rt: &reflection.RunType{ID: "k", Kind: reflection.KindTemplateLiteral}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true},
		reflection.KindProperty:          {rt: propA, wantGroupable: false, wantPredAccept: false},
		reflection.KindMethod:            {rt: &reflection.RunType{ID: "k", Kind: reflection.KindMethod}, wantGroupable: false, wantPredAccept: false},
		reflection.KindFunction:          {rt: &reflection.RunType{ID: "k", Kind: reflection.KindFunction}, wantGroupable: false, wantPredAccept: false},
		reflection.KindParameter:         {rt: &reflection.RunType{ID: "k", Kind: reflection.KindParameter}, wantGroupable: false, wantPredAccept: false},
		reflection.KindPromise:           {rt: &reflection.RunType{ID: "k", Kind: reflection.KindPromise, Child: makeRef("str")}, wantGroupable: false, wantPredAccept: false},
		reflection.KindClass:             {rt: &reflection.RunType{ID: "k", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, wantGroupable: true, wantPredAccept: true},
		reflection.KindTypeParameter:     {rt: &reflection.RunType{ID: "k", Kind: reflection.KindTypeParameter}, wantGroupable: false, wantPredAccept: false},
		reflection.KindEnum:              {rt: &reflection.RunType{ID: "k", Kind: reflection.KindEnum, Values: []any{"a", "b"}}, wantGroupable: true, wantPredAccept: true, wantWireGuard: true},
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
	ctx := &EmitContext{walker: walker, accessor: codenode.Argument("v")}

	for kind := reflection.KindNever; kind <= reflection.KindCallSignature; kind++ {
		tc, exists := cases[kind]
		if !exists {
			t.Errorf("ReflectionKind(%d) missing from TestBaseShapeKeyAndPostConstraint_EveryKindHasARow", kind)
			continue
		}
		_, gotGroupable := baseShapeKey(tc.rt, ctx, false, false)
		if gotGroupable != tc.wantGroupable {
			t.Errorf("kind %d: baseShapeKey ok=%v, want %v", kind, gotGroupable, tc.wantGroupable)
		}
		if tc.wantGroupable && !tc.wantPredAccept {
			t.Errorf("kind %d: a groupable kind needs a predicate", kind)
		}
		_, gotPredAccept := emitPostConstraintPredicate(tc.rt, ctx, codenode.Argument("v"))
		if gotPredAccept != tc.wantPredAccept {
			t.Errorf("kind %d: emitPostConstraintPredicate ok=%v, want %v", kind, gotPredAccept, tc.wantPredAccept)
		}
		guard, gotDisjoint := directBaseWireGuard(tc.rt)
		if gotWireGuard := guard != nil; gotWireGuard != tc.wantWireGuard || gotDisjoint != tc.wantDisjoint {
			t.Errorf("kind %d: directBaseWireGuard ok=%v disjoint=%v, want ok=%v disjoint=%v", kind, guard != nil, gotDisjoint, tc.wantWireGuard, tc.wantDisjoint)
		}
	}
}

// A node whose ID is on the path is not groupable even as another pointer: the guard keys by ID, as CheckWalk does.
func TestBaseShapeKey_PathGuardKeysByID(t *testing.T) {
	walker := NewWalker(&reflection.RunType{ID: "str", Kind: reflection.KindString}, "prs_str", ParseEmitter{})
	ctx := &EmitContext{walker: walker, accessor: codenode.Argument("v")}
	sameID := &reflection.RunType{ID: "arr", Kind: reflection.KindArray, Child: &reflection.RunType{ID: "arr", Kind: reflection.KindString}}
	if key, ok := baseShapeKey(sameID, ctx, false, false); ok {
		t.Errorf("a child sharing its parent's ID keyed as %q, want not groupable", key)
	}
	idLess := &reflection.RunType{Kind: reflection.KindArray, Child: &reflection.RunType{Kind: reflection.KindArray, Child: &reflection.RunType{Kind: reflection.KindString}}}
	if key, ok := baseShapeKey(idLess, ctx, false, false); !ok || key != "arr(arr(string))" {
		t.Errorf("ID-less nesting keyed as %q, %v, want arr(arr(string))", key, ok)
	}
}
