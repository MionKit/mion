package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func compileParseGraph(t *testing.T, root *reflection.RunType, types map[string]*reflection.RunType, fixedTuples bool) (code string, isNoop bool, isUnsupported bool, codes []string, crossDeps []string) {
	t.Helper()
	walker := NewWalker(root, "prs_"+root.ID, ParseEmitter{})
	walker.RefTable = types
	walker.FamilyTag = "prs"
	walker.InnerPrefix = "prs_"
	walker.FixedTuples = fixedTuples
	var sink []diagnostics.Diagnostic
	walker.DiagSink = &sink
	inner, noop, unsupported := walker.Compile()
	for _, finding := range walker.findings {
		codes = append(codes, finding.Code)
	}
	if unsupported {
		return "", false, true, codes, nil
	}
	items := walker.ContextItems.liveIn(inner)
	return strings.Join(append(items, inner), "\n"), noop, false, codes, append([]string(nil), walker.CrossFamilyDeps...)
}

func assertNoErrorOrPathArrays(t *testing.T, code string) {
	t.Helper()
	for _, forbidden := range []string{"rtErr", "er.push", "pth", "const er", "let er", "cer"} {
		if strings.Contains(code, forbidden) {
			t.Errorf("parse emitted forbidden error/path artifact %q:\n%s", forbidden, code)
		}
	}
}

func TestParseEmitter_Arrays(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	anyRT := &reflection.RunType{ID: "any", Kind: reflection.KindAny}
	symRT := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}

	arrStr := &reflection.RunType{ID: "arrStr", Kind: reflection.KindArray, Child: makeRef("str")}
	arrDate := &reflection.RunType{ID: "arrDate", Kind: reflection.KindArray, Child: makeRef("dat")}
	arrAny := &reflection.RunType{ID: "arrAny", Kind: reflection.KindArray, Child: makeRef("any")}
	arrSym := &reflection.RunType{ID: "arrSym", Kind: reflection.KindArray, Child: makeRef("sym")}
	arrNil := &reflection.RunType{ID: "arrNil", Kind: reflection.KindArray}

	types := map[string]*reflection.RunType{
		"str": strRT, "dat": dateRT, "any": anyRT, "sym": symRT,
		"arrStr": arrStr, "arrDate": arrDate, "arrAny": arrAny, "arrSym": arrSym, "arrNil": arrNil,
	}

	t.Run("string[]", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, arrStr, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"!Array.isArray(v)",
			"utl.invalid('array',",
			"new Array(v.length)",
			"typeof el0 !== 'string'",
			"v = r0",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("Date[]", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, arrDate, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"!Array.isArray(v)",
			"new Date(el0)",
			"utl.invalid('date',",
			"v = r0",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("any[] still clones", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, arrAny, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{"!Array.isArray(v)", "new Array(v.length)", "r0[i0] = v[i0]", "v = r0"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("symbol[] and nil child unsupported", func(t *testing.T) {
		for _, rt := range []*reflection.RunType{arrSym, arrNil} {
			_, _, unsupported, _, _ := compileParseGraph(t, rt, types, false)
			if !unsupported {
				t.Errorf("expected %s to be unsupported", rt.ID)
			}
		}
	})
}

func TestParseEmitter_ArrayFormatsAndContains(t *testing.T) {
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	anyRT := &reflection.RunType{ID: "any", Kind: reflection.KindAny}
	neverRT := &reflection.RunType{ID: "nev", Kind: reflection.KindNever}
	gtTenRT := &reflection.RunType{
		ID:   "gt10",
		Kind: reflection.KindNumber,
		FormatAnnotation: &reflection.FormatAnnotation{
			Name:   "numberFormat",
			Params: map[string]any{"gt": float64(10)},
		},
	}

	t.Run("minItems maxItems uniqueItems", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:    "arrFmt",
			Kind:  reflection.KindArray,
			Child: makeRef("num"),
			FormatAnnotation: &reflection.FormatAnnotation{
				Name: "formattedArray",
				Params: map[string]any{
					"minItems":    float64(1),
					"maxItems":    float64(5),
					"uniqueItems": true,
				},
			},
		}
		types := map[string]*reflection.RunType{"num": numRT, "arrFmt": rt}
		code, _, unsupported, _, _ := compileParseGraph(t, rt, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		for _, want := range []string{"v = r0", "utl.invalid('formattedArray',", "v.length >= 1", "v.length <= 5"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("contains leaf inlined", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:    "arrContLeaf",
			Kind:  reflection.KindArray,
			Child: makeRef("any"),
		}
		rt.Contains = []*reflection.ContainsCheck{{Child: makeRef("str"), Min: 1, Max: 3}}
		types := map[string]*reflection.RunType{"any": anyRT, "str": strRT, "arrContLeaf": rt}
		code, _, unsupported, _, crossDeps := compileParseGraph(t, rt, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		if len(crossDeps) != 0 {
			t.Errorf("leaf contains should inline without CrossFamilyDeps, got %v", crossDeps)
		}
		for _, want := range []string{"typeof", "=== 'string'", "< 1 ||", "> 3", "utl.invalid('array',"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("contains formatted child uses cross-family validate", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:    "arrContFmt",
			Kind:  reflection.KindArray,
			Child: makeRef("num"),
		}
		rt.Contains = []*reflection.ContainsCheck{{Child: makeRef("gt10"), Min: 1, Max: -1}}
		types := map[string]*reflection.RunType{"num": numRT, "gt10": gtTenRT, "arrContFmt": rt}
		code, _, unsupported, _, crossDeps := compileParseGraph(t, rt, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		if len(crossDeps) != 1 || !strings.HasSuffix(crossDeps[0], "_gt10") {
			t.Errorf("expected cross-family validate dep for gt10, got %v", crossDeps)
		}
		if !strings.Contains(code, "utl.invalid('array',") {
			t.Errorf("want utl.invalid('array', in:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("contains any and never short-circuit", func(t *testing.T) {
		arrAnyCont := &reflection.RunType{
			ID:    "arrAnyCont",
			Kind:  reflection.KindArray,
			Child: makeRef("num"),
		}
		arrAnyCont.Contains = []*reflection.ContainsCheck{{Child: makeRef("any"), Min: 2, Max: -1}}
		arrNeverCont := &reflection.RunType{
			ID:    "arrNevCont",
			Kind:  reflection.KindArray,
			Child: makeRef("num"),
		}
		arrNeverCont.Contains = []*reflection.ContainsCheck{{Child: makeRef("nev"), Min: 1, Max: -1}}
		types := map[string]*reflection.RunType{"num": numRT, "any": anyRT, "nev": neverRT, "arrAnyCont": arrAnyCont, "arrNevCont": arrNeverCont}

		codeAny, _, unsupported, _, _ := compileParseGraph(t, arrAnyCont, types, false)
		if unsupported || !strings.Contains(codeAny, "v.length < 2") {
			t.Errorf("any contains should check v.length < 2, got unsupported=%v:\n%s", unsupported, codeAny)
		}
		codeNev, _, unsupported, _, _ := compileParseGraph(t, arrNeverCont, types, false)
		if unsupported || !strings.Contains(codeNev, "0 < 1") {
			t.Errorf("never contains should check 0 < 1, got unsupported=%v:\n%s", unsupported, codeNev)
		}
	})

	t.Run("contains contradictions emit diagnostic", func(t *testing.T) {
		rt := &reflection.RunType{
			ID:    "arrBadCont",
			Kind:  reflection.KindArray,
			Child: makeRef("num"),
		}
		rt.Contains = []*reflection.ContainsCheck{{Child: makeRef("num"), Min: 5, Max: 2}}
		types := map[string]*reflection.RunType{"num": numRT, "arrBadCont": rt}
		_, _, unsupported, codes, _ := compileParseGraph(t, rt, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		if len(codes) == 0 || codes[0] != diagnostics.CodeFMTInvalidParams {
			t.Errorf("expected %s diagnostic, got %v", diagnostics.CodeFMTInvalidParams, codes)
		}
	})
}

func TestParseEmitter_Tuples(t *testing.T) {
	pos0, pos1, pos2 := 0, 1, 2
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	numRT := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}

	tm0Str := &reflection.RunType{ID: "tm0Str", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")}
	tm1Num := &reflection.RunType{ID: "tm1Num", Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("num")}
	tm1OptStr := &reflection.RunType{ID: "tm1OptStr", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("str")}
	tm2RestDate := &reflection.RunType{ID: "tm2RestDate", Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("dat")}
	tm1Unresolved := &reflection.RunType{ID: "tm1Unres", Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("missing")}

	emptyTup := &reflection.RunType{ID: "emptyTup", Kind: reflection.KindTuple}
	fixedTup := &reflection.RunType{ID: "fixedTup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		makeRef("tm0Str"),
		makeRef("tm1Num"),
	}}
	optRestTup := &reflection.RunType{ID: "optRestTup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		makeRef("tm0Str"),
		makeRef("tm1OptStr"),
		makeRef("tm2RestDate"),
	}}
	unresTup := &reflection.RunType{ID: "unresTup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		makeRef("tm0Str"),
		makeRef("tm1Unres"),
	}}

	types := map[string]*reflection.RunType{
		"str": strRT, "num": numRT, "dat": dateRT,
		"tm0Str": tm0Str, "tm1Num": tm1Num, "tm1OptStr": tm1OptStr, "tm2RestDate": tm2RestDate, "tm1Unres": tm1Unresolved,
		"emptyTup": emptyTup, "fixedTup": fixedTup, "optRestTup": optRestTup, "unresTup": unresTup,
	}

	t.Run("empty tuple", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, emptyTup, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		for _, want := range []string{"if (!Array.isArray(v)) throw utl.invalid('array',", "if (v.length !== 0) throw utl.invalid('tuple',", "v = []"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("fixed tuple", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, fixedTup, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		for _, want := range []string{"!Array.isArray(v)", "v.length !== 2", "utl.invalid('tuple',", "new Array(v.length)", "v = r0"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("optional + rest standard wire", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, optRestTup, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		for _, want := range []string{"!Array.isArray(v)", "1 < v.length", "=== null ||", "for (let i0 = 2; i0 < v.length; i0++)", "new Date("} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		if strings.Contains(code, "v.length > ") {
			t.Errorf("rest tuple in standard wire must not check upper length bound:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("optional + rest fixedTuples wire", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, optRestTup, types, true)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		for _, want := range []string{
			"if (!Array.isArray(v)) throw utl.invalid('array',",
			"if (v.length !== 3 || !Array.isArray(v[2])) throw new Error(tupWireErr);",
			"const tupWireErr = '[mion] Can not json decode tuple:",
			"=== 0 ||",
			"new Array(2 + rest0.length)",
			"r0[2 + i0]",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("non-serializable slot requires undefined", func(t *testing.T) {
		code, _, unsupported, _, _ := compileParseGraph(t, unresTup, types, false)
		if unsupported {
			t.Fatalf("unexpected unsupported")
		}
		if !strings.Contains(code, "v[1] !== undefined") || !strings.Contains(code, "utl.invalid('undefined',") {
			t.Errorf("expected undefined check for unresolved slot:\n%s", code)
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("any members clone in standard and fixedTuples wire", func(t *testing.T) {
		anyRT := &reflection.RunType{ID: "any", Kind: reflection.KindAny}
		tm0Any := &reflection.RunType{ID: "tm0Any", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("any")}
		tm1OptAny := &reflection.RunType{ID: "tm1OptAny", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("any")}
		tm2RestAny := &reflection.RunType{ID: "tm2RestAny", Kind: reflection.KindTupleMember, Position: &pos2, Flags: []string{"rest"}, Child: makeRef("any")}
		anyTup := &reflection.RunType{ID: "anyTup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
			makeRef("tm0Any"), makeRef("tm1OptAny"), makeRef("tm2RestAny"),
		}}
		anyTypes := map[string]*reflection.RunType{
			"any": anyRT, "tm0Any": tm0Any, "tm1OptAny": tm1OptAny, "tm2RestAny": tm2RestAny, "anyTup": anyTup,
		}
		stdCode, _, unsupported, _, _ := compileParseGraph(t, anyTup, anyTypes, false)
		if unsupported {
			t.Fatalf("unexpected unsupported for standard any tuple")
		}
		for _, want := range []string{"if (0 < v.length) {r0[0] = v[0];}", "if (1 < v.length)", "r0[i0] = v[i0]"} {
			if !strings.Contains(stdCode, want) {
				t.Errorf("want %q in:\n%s", want, stdCode)
			}
		}
		fixedCode, _, unsupported, _, _ := compileParseGraph(t, anyTup, anyTypes, true)
		if unsupported {
			t.Fatalf("unexpected unsupported for fixedTuples any tuple")
		}
		for _, want := range []string{"r0[0] = v[0];", "? undefined :", "r0[2 + i0] = rest0[i0]"} {
			if !strings.Contains(fixedCode, want) {
				t.Errorf("want %q in:\n%s", want, fixedCode)
			}
		}
	})

	t.Run("unsupported fixed and rest members propagate CodeNS", func(t *testing.T) {
		symRT := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
		tm1Sym := &reflection.RunType{ID: "tm1Sym", Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("sym")}
		tm1RestSym := &reflection.RunType{ID: "tm1RestSym", Kind: reflection.KindTupleMember, Position: &pos1, Flags: []string{"rest"}, Child: makeRef("sym")}
		badFixed := &reflection.RunType{ID: "badFixed", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0Str"), makeRef("tm1Sym")}}
		badRest := &reflection.RunType{ID: "badRest", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0Str"), makeRef("tm1RestSym")}}
		badTypes := map[string]*reflection.RunType{
			"str": strRT, "sym": symRT, "tm0Str": tm0Str, "tm1Sym": tm1Sym, "tm1RestSym": tm1RestSym,
			"badFixed": badFixed, "badRest": badRest,
		}
		for _, rt := range []*reflection.RunType{badFixed, badRest} {
			_, _, unsupported, _, _ := compileParseGraph(t, rt, badTypes, false)
			if !unsupported {
				t.Errorf("expected %s to be unsupported", rt.ID)
			}
		}
	})
}

func TestParseEmitter_SetAndMap(t *testing.T) {
	strRT := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	bigRT := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	dateRT := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	symRT := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	anyRT := &reflection.RunType{ID: "any", Kind: reflection.KindAny}

	setItem := &reflection.RunType{ID: "setItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: makeRef("dat")}
	setRT := &reflection.RunType{
		ID:        "setDate",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindSet,
		Arguments: []*reflection.RunType{makeRef("setItem")},
		FormatAnnotation: &reflection.FormatAnnotation{
			Name:   "formattedSet",
			Params: map[string]any{"minItems": float64(1)},
		},
	}
	setSymItem := &reflection.RunType{ID: "setSymItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: makeRef("sym")}
	setSymRT := &reflection.RunType{
		ID:        "setSym",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindSet,
		Arguments: []*reflection.RunType{makeRef("setSymItem")},
	}

	mapKey := &reflection.RunType{ID: "mapKey", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: makeRef("big")}
	mapVal := &reflection.RunType{ID: "mapVal", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Child: makeRef("str")}
	mapRT := &reflection.RunType{
		ID:        "mapBigStr",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindMap,
		Arguments: []*reflection.RunType{makeRef("mapKey"), makeRef("mapVal")},
	}

	mapAnyKey := &reflection.RunType{ID: "mapAnyKey", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: makeRef("any")}
	mapAnyVal := &reflection.RunType{ID: "mapAnyVal", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Child: makeRef("any")}
	mapAnyRT := &reflection.RunType{
		ID:        "mapAny",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindMap,
		Arguments: []*reflection.RunType{makeRef("mapAnyKey"), makeRef("mapAnyVal")},
	}

	mapBadKey := &reflection.RunType{ID: "mapBadKey", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: makeRef("sym")}
	mapSymRT := &reflection.RunType{
		ID:        "mapSym",
		Kind:      reflection.KindClass,
		SubKind:   reflection.SubKindMap,
		Arguments: []*reflection.RunType{makeRef("mapBadKey"), makeRef("mapVal")},
	}

	types := map[string]*reflection.RunType{
		"str": strRT, "big": bigRT, "dat": dateRT, "sym": symRT, "any": anyRT,
		"setItem": setItem, "setDate": setRT, "setSymItem": setSymItem, "setSym": setSymRT,
		"mapKey": mapKey, "mapVal": mapVal, "mapBigStr": mapRT,
		"mapAnyKey": mapAnyKey, "mapAnyVal": mapAnyVal, "mapAny": mapAnyRT,
		"mapBadKey": mapBadKey, "mapSym": mapSymRT,
	}

	t.Run("Set<Date> with minItems", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, setRT, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"!Array.isArray(v)",
			"if (!Array.isArray(v)) throw utl.invalid('array',",
			"new Set()",
			"new Date(el0)",
			"s0.add(el0)",
			"v = s0",
			"utl.invalid('formattedSet',",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("Set<symbol> unsupported", func(t *testing.T) {
		_, _, unsupported, _, _ := compileParseGraph(t, setSymRT, types, false)
		if !unsupported {
			t.Errorf("expected Set<symbol> to be unsupported")
		}
	})

	t.Run("Map<bigint, string>", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, mapRT, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{
			"!Array.isArray(v)",
			"if (!Array.isArray(v)) throw utl.invalid('array',",
			"new Map()",
			"if (!Array.isArray(e0)) throw utl.invalid('array','$['+i0+']',utl.kindOf(e0));",
			"if (e0.length !== 2) throw utl.invalid('tuple','$['+i0+']',utl.kindOf(e0));",
			"utl.invalid('tuple',",
			"BigInt(k0)",
			"typeof val0 !== 'string'",
			"m0.set(k0, val0)",
			"v = m0",
		} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("Map<any, any> skips key/value locals", func(t *testing.T) {
		code, noop, unsupported, _, _ := compileParseGraph(t, mapAnyRT, types, false)
		if unsupported || noop {
			t.Fatalf("unexpected unsupported=%v noop=%v", unsupported, noop)
		}
		for _, want := range []string{"if (e0.length !== 2) throw utl.invalid('tuple',", "m0.set(e0[0], e0[1])"} {
			if !strings.Contains(code, want) {
				t.Errorf("want %q in:\n%s", want, code)
			}
		}
		assertNoErrorOrPathArrays(t, code)
	})

	t.Run("Map<symbol, string> unsupported", func(t *testing.T) {
		_, _, unsupported, _, _ := compileParseGraph(t, mapSymRT, types, false)
		if !unsupported {
			t.Errorf("expected Map<symbol, string> to be unsupported")
		}
	})
}
