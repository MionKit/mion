package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func makeProp(id, name string, childID string, optional bool) *reflection.RunType {
	return &reflection.RunType{
		ID:         id,
		Kind:       reflection.KindProperty,
		Name:       name,
		IsSafeName: true,
		Optional:   optional,
		Child:      makeRef(childID),
	}
}

func TestParseEmitter_Objects(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	anyRT := &reflection.RunType{ID: "any", Kind: reflection.KindAny}
	unkRT := &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}
	symRT := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	fnRT := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	arrSymRT := &reflection.RunType{ID: "arrSym", Kind: reflection.KindArray, Child: makeRef("sym")}

	pName := makeProp("pName", "name", "str", false)
	pAge := makeProp("pAge", "age", "num", true)
	pMeta := makeProp("pMeta", "meta", "unk", false)
	pTag := makeProp("pTag", "tag", "any", false)
	pSym := makeProp("pSym", "sym", "sym", false)
	pStatic := &reflection.RunType{ID: "pStatic", Kind: reflection.KindProperty, Name: "ver", IsSafeName: true, IsStatic: true, Child: makeRef("num")}
	pMethod := &reflection.RunType{ID: "pMethod", Kind: reflection.KindMethod, Name: "greet", IsSafeName: true, Child: makeRef("fn")}
	pCall := &reflection.RunType{ID: "pCall", Kind: reflection.KindCallSignature}
	pBadProp := makeProp("pBadProp", "bad", "arrSym", false)

	objMixed := &reflection.RunType{
		ID:       "objMixed",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pName"), makeRef("pAge"), makeRef("pMeta"), makeRef("pTag")},
	}
	objAllOpt := &reflection.RunType{
		ID:       "objAllOpt",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pAge")},
	}
	objEmpty := &reflection.RunType{
		ID:   "objEmpty",
		Kind: reflection.KindObjectLiteral,
	}
	objDataOnly := &reflection.RunType{
		ID:       "objDataOnly",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pName"), makeRef("pSym"), makeRef("pStatic"), makeRef("pMethod")},
	}
	objCallable := &reflection.RunType{
		ID:       "objCallable",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pCall"), makeRef("pName")},
	}
	objUnsupportedProp := &reflection.RunType{
		ID:       "objUnsupportedProp",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pBadProp")},
	}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "any": anyRT, "unk": unkRT, "sym": symRT, "fn": fnRT, "arrSym": arrSymRT,
		"pName": pName, "pAge": pAge, "pMeta": pMeta, "pTag": pTag, "pSym": pSym,
		"pStatic": pStatic, "pMethod": pMethod, "pCall": pCall, "pBadProp": pBadProp,
		"objMixed": objMixed, "objAllOpt": objAllOpt, "objEmpty": objEmpty,
		"objDataOnly": objDataOnly, "objCallable": objCallable, "objUnsupportedProp": objUnsupportedProp,
	}

	t.Run("required, optional, and any/unknown properties", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, objMixed, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"typeof v === 'object' && v !== null && !Array.isArray(v)",
			"utl.serializationError('object')",
			"const r0 = {};",
			"typeof el0 !== 'string'",
			"r0.name = el0;",
			"if (v.age !== undefined)",
			"r0.age = el1;",
			"if (!('meta' in v)) throw utl.serializationError('unknown');",
			"r0.meta = v.meta;",
			"if (!('tag' in v)) throw utl.serializationError('any');",
			"r0.tag = v.tag;",
			"v = r0;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "utl.validationError('never')") {
			t.Errorf("non-strict parse must not emit unknown-key throw:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("all-optional and empty objects emit brand guard", func(t *testing.T) {
		for _, rt := range []*reflection.RunType{objAllOpt, objEmpty} {
			code, noop, unsupported, _, _ := compileParseGraph(t, rt, types, false)
			if unsupported || noop {
				t.Fatalf("%s: unexpected unsupported=%v noop=%v", rt.ID, unsupported, noop)
			}
			if !strings.Contains(code, "Object.prototype.toString.call(v) === '[object Object]'") {
				t.Errorf("%s: want brand guard in:\n%s", rt.ID, code)
			}
			assertNoErrorOrPathArrays(t, code)
		}
	})

	t.Run("DataOnly drops methods, statics, and symbols", func(t *testing.T) {
		code, noop, unsupported, codes, _ := compileParseGraph(t, objDataOnly, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, forbidden := range []string{"r0.sym", "r0.ver", "r0.greet"} {
			if strings.Contains(code, forbidden) {
				t.Errorf("dropped member %q leaked into:\n%s", forbidden, code)
			}
		}
		if len(codes) == 0 {
			t.Errorf("expected drop diagnostics for static/method/symbol members")
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("callable interface and non-data prop array are unsupported", func(t *testing.T) {
		for _, rt := range []*reflection.RunType{objCallable, objUnsupportedProp} {
			_, _, unsupported, _, _ := compileParseGraph(t, rt, types, false)
			if !unsupported {
				t.Errorf("%s: want unsupported=true", rt.ID)
			}
		}
	})

	t.Run("checkUnknowns strict emitter rejects undeclared keys", func(t *testing.T) {
		walker := NewWalker(objMixed, "prst_objMixed", ParseStrictEmitter{})
		walker.RefTable = types
		walker.InnerPrefix = "prst_"
		inner, noop, unsupported := walker.Compile()
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		code := strings.Join(append(walker.ContextItems.liveIn(inner), inner), "\n")
		if !strings.Contains(code, "utl.validationError('never')") {
			t.Errorf("want strict unknown-key throw in:\n%s", code)
		}
		strictPos := strings.Index(code, "utl.validationError('never')")
		rebindPos := strings.Index(code, "v = r0;")
		if strictPos < 0 || rebindPos < 0 || strictPos > rebindPos {
			t.Errorf("strict check must run before v = r0 rebind:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})
}

func TestParseEmitter_RecordsAndIndexSignatures(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	symRT := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	fnRT := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	arrSymRT := &reflection.RunType{ID: "arrSym", Kind: reflection.KindArray, Child: makeRef("sym")}

	tlKey := &reflection.RunType{
		ID:   "tlKey",
		Kind: reflection.KindTemplateLiteral,
		Literal: map[string]any{
			"templateLiteral": map[string]any{
				"texts":        []any{"k_", ""},
				"placeholders": []any{map[string]any{"kind": int(reflection.KindString)}},
			},
		},
	}

	idxPlain := &reflection.RunType{ID: "idxPlain", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")}
	idxTL := &reflection.RunType{ID: "idxTL", Kind: reflection.KindIndexSignature, Index: makeRef("tlKey"), Child: makeRef("date")}
	idxSymKey := &reflection.RunType{ID: "idxSymKey", Kind: reflection.KindIndexSignature, Index: makeRef("sym"), Child: makeRef("num")}
	idxFnVal := &reflection.RunType{ID: "idxFnVal", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("fn")}
	idxBad := &reflection.RunType{ID: "idxBad", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("arrSym")}
	pId := makeProp("pId", "id", "str", false)

	recPlain := &reflection.RunType{
		ID:       "recPlain",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("idxPlain")},
	}
	recTLWithSibling := &reflection.RunType{
		ID:       "recTLWithSibling",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pId"), makeRef("idxTL")},
	}
	recCombined := &reflection.RunType{
		ID:       "recCombined",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("idxTL"), makeRef("idxPlain")},
	}
	recDroppedSigs := &reflection.RunType{
		ID:       "recDroppedSigs",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pId"), makeRef("idxSymKey"), makeRef("idxFnVal")},
	}
	recUnsupported := &reflection.RunType{
		ID:       "recUnsupported",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("idxBad")},
	}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "date": dateRT, "sym": symRT, "fn": fnRT, "arrSym": arrSymRT,
		"tlKey": tlKey, "pId": pId,
		"idxPlain": idxPlain, "idxTL": idxTL, "idxSymKey": idxSymKey, "idxFnVal": idxFnVal, "idxBad": idxBad,
		"recPlain": recPlain, "recTLWithSibling": recTLWithSibling, "recCombined": recCombined,
		"recDroppedSigs": recDroppedSigs, "recUnsupported": recUnsupported,
	}

	t.Run("Record<string, number>", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, recPlain, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"Object.prototype.toString.call(v) === '[object Object]'",
			"for (const k0 in v)",
			"utl.serializationError('safe property name')",
			"typeof el0 !== 'number'",
			"r0[k0] = el0;",
			"v = r0;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("template-literal index signature skips declared sibling and rejects unmatched keys", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, recTLWithSibling, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			`if (k0 === 'id') continue;`,
			"reIdx0.test(k0)",
			"new Date(el0)",
			"throw utl.validationError('never');",
			"r0.id = el1;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("combined patterned and unpatterned index signatures dispatch pattern first then fallback", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, recCombined, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"reIdx0.test(k0)",
			"new Date(el0)",
			"typeof el1 !== 'number'",
			"r0[k0] = el1;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "utl.validationError('never')") {
			t.Errorf("combined index signature must fall back to unpatterned signature, not reject:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("symbol-keyed and function-valued index signatures drop with diagnostics", func(t *testing.T) {
		code, noop, unsupported, codes, _ := compileParseGraph(t, recDroppedSigs, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		if strings.Contains(code, "for (const ") {
			t.Errorf("dropped index signatures must not emit a loop:\n%s", code)
		}
		if len(codes) < 2 {
			t.Errorf("expected drop diagnostics for symbol-keyed and function-valued index signatures, got %v", codes)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("index signature with unsupported value type propagates CodeNS", func(t *testing.T) {
		_, _, unsupported, _, _ := compileParseGraph(t, recUnsupported, types, false)
		if !unsupported {
			t.Errorf("want unsupported=true")
		}
	})
}

func TestParseEmitter_ObjectConstraintsAndClasses(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	pA := makeProp("pA", "a", "str", false)

	objFmt := &reflection.RunType{
		ID:       "objFmt",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pA")},
		FormatAnnotation: &reflection.FormatAnnotation{
			Name:   "formattedObject",
			Params: map[string]any{"minProperties": 1.0, "maxProperties": 3.0},
		},
	}

	objPattern := &reflection.RunType{
		ID:       "objPattern",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pA")},
	}
	objPattern.PatternProps = []*reflection.PatternPropCheck{{Source: "^d_", Key: makeRef("str"), Value: makeRef("dat")}}

	keyFmt := &reflection.RunType{
		ID:               "keyFmt",
		Kind:             reflection.KindString,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "minLength", Params: map[string]any{"min": 2.0}},
	}
	objPropNames := &reflection.RunType{
		ID:       "objPropNames",
		Kind:     reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pA")},
	}
	objPropNames.PropNames = []*reflection.RunType{makeRef("keyFmt")}

	namedClass := &reflection.RunType{
		ID:       "namedClass",
		Kind:     reflection.KindClass,
		SubKind:  reflection.SubKindNone,
		TypeName: "User",
		Children: []*reflection.RunType{makeRef("pA")},
	}
	anonClass := &reflection.RunType{
		ID:       "anonClass",
		Kind:     reflection.KindClass,
		SubKind:  reflection.SubKindNone,
		TypeName: "\xfeclass",
		Children: []*reflection.RunType{makeRef("pA")},
	}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "dat": dateRT, "pA": pA, "keyFmt": keyFmt,
		"objFmt": objFmt, "objPattern": objPattern, "objPropNames": objPropNames,
		"namedClass": namedClass, "anonClass": anonClass,
	}

	t.Run("FormattedObject minProperties/maxProperties", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, objFmt, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		if !strings.Contains(code, "utl.validationError('formattedObject')") {
			t.Errorf("want formattedObject validationError in:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("patternProperties decodes matching keys, keeps unrelated keys, and preserves unsafe-key SerializationError", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, objPattern, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"reIdx0.test(k0)",
			"new Date(el0)",
			"r0[k0] = v[k0];",
			"e0.expected === 'safe property name'",
			"utl.validationError('object')",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "utl.validationError('never')") {
			t.Errorf("patternProperties must not reject unrelated keys:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("propertyNames validates every key without error arrays", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, objPropNames, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		if !strings.Contains(code, "utl.validationError('object')") {
			t.Errorf("want propertyNames validationError in:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("named class wraps with class serializer and validates custom serialize branch, anonymous stays structural", func(t *testing.T) {
		namedCode, noop, unsupported, _, _ := compileParseGraph(t, namedClass, types, false)
		if unsupported || noop {
			t.Fatalf("namedClass: unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"utl.getClassSerializer(",
			"utl.deserializeClass(",
			"?.fn(v) ?? true",
			"utl.validationError('object')",
			"const r0 = {};",
		} {
			if !strings.Contains(namedCode, want) {
				t.Errorf("namedClass: want %q in:\n%s", want, namedCode)
			}
		}
		assertNoErrorOrPathArrays(t, namedCode)

		anonCode, noop, unsupported, _, _ := compileParseGraph(t, anonClass, types, false)
		if unsupported || noop {
			t.Fatalf("anonClass: unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		if strings.Contains(anonCode, "getClassSerializer") {
			t.Errorf("anonClass must not emit class serializer lookup:\n%s", anonCode)
		}
		assertNoErrorOrPathArrays(t, anonCode)
	})
}
