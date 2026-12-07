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
			"utl.validationError('union')",
			"utl.serializationError('union')",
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
		for _, want := range []string{"v === 'a'", "v === 'b'", "utl.serializationError('union')"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "try {") {
			t.Errorf("plain literal union should not emit try/catch:\n%s", code)
		}
	})

	t.Run("formatted string union tracks ValidationError separately from SerializationError", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, uEmailNum, types, false)
		if unsupported {
			t.Fatal("expected formatted string union to be supported")
		}
		for _, want := range []string{
			"typeof v === 'string'",
			"utl.validationError('stringFormat')",
			".name === 'ValidationError'",
			"utl.validationError('union')",
			"utl.serializationError('union')",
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
			"default: throw utl.serializationError('union')",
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
			"if (!Array.isArray(v) || v.length !== 2 || typeof v[0] !== 'number') throw utl.serializationError('union');",
			"switch (",
			"case 0:",
			"case 1:",
			"default: throw utl.serializationError('union');",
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
		for _, want := range []string{"typeof v[0] !== 'number'", "case 0:", "case 1:"} {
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
			"utl.serializationError('object')",
			"case 0:",
			"case 2:",
			"default: throw utl.serializationError('union');",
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
			if !strings.Contains(code, "utl.validationError('union')") {
				t.Errorf("%s: want union ValidationError for unknown member keys in:\n%s", rt.ID, code)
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
		if strings.Contains(code, "default: throw utl.serializationError('union');") {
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
			"utl.validationError('union')",
			"hUKFA",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
	})
}
