package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
			"utl.invalid('object',",
			"typeof el0 !== 'string'",
			"const r0 = {name:el0,meta:v.meta,tag:v.tag};",
			"if (v.age !== undefined)",
			"r0.age = el1;",
			"v = r0;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "utl.invalid('never',") {
			t.Errorf("non-strict parse must not emit unknown-key throw:\n%s", code)
		}
		// JSON drops a key holding undefined, so a missing required any / unknown key is valid wire.
		if strings.Contains(code, "'undefined'") {
			t.Errorf("a missing any / unknown key must parse:\n%s", code)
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
		walker := NewWalker(objMixed, "prst_objMixed", ParseEmitter{keyCheck: keyCheckAll})
		walker.RefTable = types
		walker.InnerPrefix = "prst_"
		compiled := compileText(walker)
		if compiled.unsupported || compiled.noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", compiled.unsupported, compiled.noop)
		}
		code := compiled.lineList()
		if !strings.Contains(code.js, "utl.invalid('never',") {
			t.Errorf("want strict unknown-key throw in:\n%s", code)
		}
		strictPos := strings.Index(code.js, "utl.invalid('never',")
		rebindPos := strings.Index(code.js, "v = r0;")
		if strictPos < 0 || rebindPos < 0 || strictPos > rebindPos {
			t.Errorf("strict check must run before v = r0 rebind:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code.js)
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
			unsafeKeyThrow(codenode.Key("k0", nil)).Src(),
			"if (!Number.isFinite(el0)) throw",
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
			"throw utl.invalid('never',",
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
			"if (!Number.isFinite(el1)) throw",
			"r0[k0] = el1;",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "utl.invalid('never',") {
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
		if !strings.Contains(code, "utl.invalid('formattedObject',") {
			t.Errorf("want formattedObject utl.invalid in:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("patternProperties decodes matching keys, keeps unrelated keys, and throws unsafeKeyThrow", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, objPattern, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"reIdx0.test(k0)",
			"new Date(el0)",
			"r0[k0] = v[k0];",
			unsafeKeyThrow(codenode.Key("k0", nil)).Src(),
			"utl.invalid('object',",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "utl.invalid('never',") {
			t.Errorf("patternProperties must not reject unrelated keys:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("propertyNames validates every key without error arrays", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, objPropNames, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		if !strings.Contains(code, "utl.invalid('minLength',") || !strings.Contains(code, ",'string');") {
			t.Errorf("want the refused key reported as a minLength string in:\n%s", code)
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
			"utl.newClassInstance(",
			"if (v.a !== undefined) ci0.a = v.a;",
			"?.fn(v) ?? true",
			"utl.invalid('object',",
			"const r0 = {a:el0};",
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

func TestParseEmitter_SinglePassTypedObjectLiteral(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	obj := &reflection.RunType{
		ID:   "objTyped",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{ID: "pName", Kind: reflection.KindPropertySignature, Name: "name", IsSafeName: true, Child: strRT},
			{ID: "pAge", Kind: reflection.KindPropertySignature, Name: "age", IsSafeName: true, Optional: true, Child: numRT},
		},
	}

	compileTyped := func(emitter Emitter, tag string, typed bool) printedText {
		walker := NewWalker(obj, tag+"_"+obj.ID, emitter)
		walker.FamilyTag = tag
		walker.Typed = typed
		walker.RefTable = map[string]*reflection.RunType{"str": strRT, "num": numRT, "objTyped": obj}
		compiled := compileText(walker)
		if compiled.unsupported || compiled.noop {
			t.Fatalf("%s: unexpected unsupported=%v noop=%v", tag, compiled.unsupported, compiled.noop)
		}
		return compiled.inner
	}

	for _, tc := range []struct {
		tag     string
		emitter Emitter
	}{
		{"prs", ParseEmitter{strategy: parseStrategyClone}},
		{"prc", ParseEmitter{strategy: parseStrategyCompact}},
	} {
		typed, untyped := compileTyped(tc.emitter, tc.tag, true), compileTyped(tc.emitter, tc.tag, false)
		if !strings.Contains(typed.ts, "const r0: T_objTyped = {name:el0};") {
			t.Errorf("%s ts output missing typed single-pass literal:\n%s", tc.tag, typed.ts)
		}
		if typed.js != untyped.js {
			t.Errorf("%s: the typed tree prints other JS:\ntyped:   %s\nuntyped: %s", tc.tag, typed.js, untyped.js)
		}
	}

	mutTS := compileTyped(ParseEmitter{strategy: parseStrategyMutate}, "prm", true).ts
	if strings.Contains(mutTS, "T_objTyped") {
		t.Errorf("prm must not annotate in-place mutate with T_objTyped:\n%s", mutTS)
	}

	// Readonly optional writes fail to type-check against T_<id>.
	roObj := &reflection.RunType{
		ID:   "objRoOpt",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{ID: "pName", Kind: reflection.KindPropertySignature, Name: "name", IsSafeName: true, Child: strRT},
			{ID: "pAge", Kind: reflection.KindPropertySignature, Name: "age", IsSafeName: true, Optional: true, Readonly: true, Child: numRT},
		},
	}
	for _, tc := range []struct {
		tag     string
		emitter Emitter
	}{
		{"prs", ParseEmitter{strategy: parseStrategyClone}},
		{"prc", ParseEmitter{strategy: parseStrategyCompact}},
	} {
		walker := NewWalker(roObj, tc.tag+"_"+roObj.ID, tc.emitter)
		walker.FamilyTag = tc.tag
		walker.Typed = true
		walker.RefTable = map[string]*reflection.RunType{"str": strRT, "num": numRT, "objRoOpt": roObj}
		compiled := compileText(walker)
		if compiled.unsupported || compiled.noop {
			t.Fatalf("%s roObj: unexpected unsupported=%v noop=%v", tc.tag, compiled.unsupported, compiled.noop)
		}
		tsOut := compiled.inner.ts
		if strings.Contains(tsOut, "r0: T_objRoOpt") || !strings.Contains(tsOut, "const r0: any = {};") {
			t.Errorf("%s roObj must fall back to r0: any = {}:\n%s", tc.tag, tsOut)
		}
	}
}

func TestParseEmitter_RequiredAnyKeyMissingWritesUndefined(t *testing.T) {
	types := map[string]*reflection.RunType{
		"unk":   {ID: "unk", Kind: reflection.KindUnknown},
		"pMeta": makeProp("pMeta", "meta", "unk", false),
		"pCtor": makeProp("pCtor", "constructor", "unk", false),
	}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pMeta"), makeRef("pCtor")}}
	types["obj"] = obj
	cases := []struct {
		strategy parseStrategy
		want     []string
	}{
		{parseStrategyClone, []string{"meta:v.meta,", "constructor:(Object.prototype.propertyIsEnumerable.call(v, 'constructor') ? v.constructor : undefined)"}},
		{parseStrategyMutate, []string{"if (!('meta' in v)) v.meta = undefined;", "if (!(Object.prototype.propertyIsEnumerable.call(v, 'constructor'))) v.constructor = undefined;"}},
	}
	for _, tc := range cases {
		walker := NewWalker(obj, "prs_obj", ParseEmitter{strategy: tc.strategy})
		walker.RefTable = types
		walker.FamilyTag = "prs"
		walker.InnerPrefix = "prs_"
		compiled := compileText(walker)
		if compiled.unsupported {
			t.Fatalf("strategy %d: unexpected unsupported", tc.strategy)
		}
		for _, want := range tc.want {
			if !strings.Contains(compiled.inner.js, want) {
				t.Errorf("strategy %d: want %q in:\n%s", tc.strategy, want, compiled.inner)
			}
		}
		if strings.Contains(compiled.inner.js, "throw utl.invalid('unknown'") {
			t.Errorf("strategy %d: a missing unknown key must parse:\n%s", tc.strategy, compiled.inner)
		}
	}
}

func TestParseStrict_DroppedRequiredKeySkipsTheKeyCount(t *testing.T) {
	types := map[string]*reflection.RunType{
		"unk":   {ID: "unk", Kind: reflection.KindUnknown},
		"undef": {ID: "undef", Kind: reflection.KindUndefined},
		"num":   {ID: "num", Kind: reflection.KindNumber},
		"pUnk":  {ID: "pUnk", Kind: reflection.KindPropertySignature, Name: "p0", IsSafeName: true, Child: makeRef("unk")},
		"pUnd":  makeProp("pUnd", "u", "undef", false),
		"pNum":  makeProp("pNum", "n", "num", false),
		"str":   {ID: "str", Kind: reflection.KindString},
		"nul":   {ID: "nul", Kind: reflection.KindNull},
		"uStr":  {ID: "uStr", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("undef")}},
		"pUStr": makeProp("pUStr", "s", "uStr", false),
		"uNul":  {ID: "uNul", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("nul"), makeRef("undef")}},
		"pUNul": makeProp("pUNul", "z", "uNul", false),
	}
	cases := []struct {
		name      string
		children  []string
		wantCount bool
	}{
		{"unknown key", []string{"pUnk", "pNum"}, false},
		{"undefined key", []string{"pUnd", "pNum"}, false},
		{"no droppable key", []string{"pNum"}, true},
		// A union writes a bare undefined as null, so JSON keeps its key.
		{"bare union key", []string{"pUStr", "pNum"}, true},
		// null | undefined: undefined is the `[1, null]` pair, so JSON keeps its key.
		{"paired union key", []string{"pUNul", "pNum"}, true},
	}
	emitters := map[string]Emitter{
		"clone":  ParseEmitter{strategy: parseStrategyClone, keyCheck: keyCheckAll},
		"mutate": ParseEmitter{strategy: parseStrategyMutate, keyCheck: keyCheckAll},
	}
	for _, tc := range cases {
		children := make([]*reflection.RunType, 0, len(tc.children))
		for _, id := range tc.children {
			children = append(children, makeRef(id))
		}
		obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: children}
		types["obj"] = obj
		for label, emitter := range emitters {
			walker := NewWalker(obj, "prs_obj", emitter)
			walker.RefTable = types
			walker.FamilyTag = "prs"
			walker.InnerPrefix = "prs_"
			code := compileText(walker).inner
			if got := strings.Contains(code.js, "cntEK("); got != tc.wantCount {
				t.Errorf("%s %s: key count present=%v, want %v:\n%s", tc.name, label, got, tc.wantCount, code)
			}
			if !strings.Contains(code.js, "hUKFA(v, ") {
				t.Errorf("%s %s: want the key scan:\n%s", tc.name, label, code)
			}
		}
	}
}
