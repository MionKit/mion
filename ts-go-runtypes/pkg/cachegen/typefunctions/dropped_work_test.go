package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// The tree check fails every compile here that loses a frame or leaves a hoisted line out.

func TestCompile_ALeftOutLineShipsNoDependency(t *testing.T) {
	allowLeftOutLines(t)
	walker := NewWalker(&reflection.RunType{ID: "str", Kind: reflection.KindString}, "val_str", ValidateEmitter{})
	walker.InnerPrefix = "val_"
	ctx := &EmitContext{walker: walker}
	ctx.registerRTLookup("prs_unread")
	ctx.registerRTLookup("val_unread")
	walker.UpdateDependencies("val_unread", false)
	walker.UpdateDependencies("val_noLine", false)
	const pureFn = "mionFormats::unread"
	ctx.UsePureFn(pureFn)
	walker.AddPureFnDependency("mionFormats::noLine")
	if lines := declaredLines(walker).js; !strings.Contains(lines, pureFnAliasFor(pureFn)) || !strings.Contains(lines, "prs_unread") {
		t.Fatalf("the unread lines are not declared:\n%s", lines)
	}
	compileText(walker)
	if !slices.Equal(walker.RTDependencies, []string{"val_noLine"}) || len(walker.CrossFamilyDeps) != 0 {
		t.Errorf("want only val_noLine kept, got %v and cross-family %v", walker.RTDependencies, walker.CrossFamilyDeps)
	}
	if !slices.Equal(walker.PureFnDependencies, []protocol.PureFnDep{{ID: "mionFormats::noLine"}}) {
		t.Errorf("want only the pure fn with no line kept, got %v", walker.PureFnDependencies)
	}
}

type askFirstRow struct {
	name     string
	rt       *reflection.RunType
	families []string
	// want and wantNo are texts the printed function has and has not.
	want, wantNo []string
	// typedInput asks for the walk over typed JSON.
	typedInput bool
	// crossDeps are the entries of other families it imports, pureFns the pure functions besides the error push.
	crossDeps, pureFns []string
}

func runAskFirstRows(t *testing.T, rows []askFirstRow) {
	t.Helper()
	for _, row := range rows {
		for _, familyKey := range row.families {
			for _, typed := range []bool{false, true} {
				t.Run(row.name+"/"+familyKey, func(t *testing.T) {
					walker := NewWalker(row.rt, familyKey, FamilyByKey(familyKey).Emitter)
					walker.Typed, walker.FamilyTag, walker.InnerPrefix = typed, FamilyByKey(familyKey).Settings.Tag, "own_"
					if row.typedInput {
						walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
					}
					js := compileText(walker).all().js
					for _, want := range row.want {
						if !strings.Contains(js, want) {
							t.Errorf("no %q in:\n%s", want, js)
						}
					}
					for _, wantNo := range row.wantNo {
						if strings.Contains(js, wantNo) {
							t.Errorf("%q in:\n%s", wantNo, js)
						}
					}
					var pureFns []string
					for _, dep := range walker.PureFnDependencies {
						if dep.ID != purefnids.NewRunTypeErr {
							pureFns = append(pureFns, dep.ID)
						}
					}
					if !slices.Equal(walker.CrossFamilyDeps, row.crossDeps) || !slices.Equal(pureFns, row.pureFns) {
						t.Errorf("want the dependencies %v and %v, got %v and %v", row.crossDeps, row.pureFns, walker.CrossFamilyDeps, pureFns)
					}
				})
			}
		}
	}
}

func TestDateBounds_ReadAKeyOnlyForABound(t *testing.T) {
	native := func(id string, params map[string]any) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: reflection.SubKindDate,
			FormatAnnotation: &reflection.FormatAnnotation{Name: "nativeDate", Params: params}}
	}
	const isDate, dateKey, isTime, timeKey = purefnids.IsDateStringYMD, purefnids.DateStrToMs, purefnids.IsTimeStringISOTZ, purefnids.TimeStrToMs
	iso := map[string]any{"format": "ISO"}
	checks := []string{"validate", "validationErrors"}
	runAskFirstRows(t, []askFirstRow{
		{name: "date", rt: formattedString("d1", "date", iso), families: checks, pureFns: []string{isDate}},
		{name: "date with a bound", rt: formattedString("d2", "date", map[string]any{"format": "ISO", "min": "2020-01-01"}), families: checks, pureFns: []string{isDate, dateKey}},
		{name: "time", rt: formattedString("t1", "time", iso), families: checks, pureFns: []string{isTime}},
		{name: "time with a bound", rt: formattedString("t2", "time", map[string]any{"format": "ISO", "min": "10:00:00Z"}), families: checks, pureFns: []string{isTime, timeKey}},
		{name: "date-time", rt: formattedString("dt1", "dateTime", map[string]any{"date": iso, "time": iso, "splitChar": "T"}), families: checks, pureFns: []string{isDate, isTime}},
		{name: "date-time with a bound", rt: formattedString("dt2", "dateTime", map[string]any{"date": iso, "time": iso, "splitChar": "T", "min": "2020-01-01T00:00:00Z"}), families: checks, pureFns: []string{isDate, isTime, dateKey, timeKey}},
		{name: "date, one bound nobody can read", rt: formattedString("d3", "date", map[string]any{"format": "ISO", "min": "2020-01-01", "max": "nope"}), families: checks, wantNo: []string{"inBounds", "bKey"}, pureFns: []string{isDate, dateKey}},
		{name: "date, two relative bounds", rt: formattedString("d4", "date", map[string]any{"format": "ISO", "min": "now-P1D", "max": "now+P1D"}), families: checks, pureFns: []string{isDate, purefnids.RelativeNowKey, dateKey}},
		{name: "Date", rt: native("n1", map[string]any{}), families: checks, wantNo: []string{">="}},
		{name: "Date with a bound", rt: native("n2", map[string]any{"min": "2020-01-01T00:00:00Z"}), families: checks, want: []string{"v.getTime()>=1577836800000"}},
	})
}

func TestMergedProps_AskWhoTransformsBeforeTheGuards(t *testing.T) {
	str, num, big := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}, &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	short := formattedString("f1", "stringFormat", map[string]any{"maxLength": 5.0})
	encoders := []string{"prepareForJsonMutate", "prepareForJsonClone", "compactForJson"}
	runAskFirstRows(t, []askFirstRow{
		{name: "none transforms", rt: unionOf("u1", objectOf("o1", prop("", "a", false, short), prop("", "x", false, big)), objectOf("o2", prop("", "a", false, num), prop("", "y", false, str))), families: encoders, wantNo: []string{"typeof v.a", "[0,"}},
		{name: "one transforms", rt: unionOf("u2", objectOf("o3", prop("", "a", false, big)), objectOf("o4", prop("", "a", false, short))), families: encoders, want: []string{"typeof v.a==='bigint'", "[1,v.a]"}, crossDeps: []string{"Eq2V_f1"}},
	})
}

func TestIndexLoops_CompileOnlyTheArmsTheyWrite(t *testing.T) {
	str, num, big := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}, &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	anything, absent := &reflection.RunType{ID: "a1", Kind: reflection.KindAny}, &reflection.RunType{ID: "un1", Kind: reflection.KindUndefined}
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	key := templateKey()
	index := func(key, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindIndexSignature, Index: key, Child: child}
	}
	patterned := func(id string, pattern *reflection.RunType, signatures ...*reflection.RunType) *reflection.RunType {
		return withPatternProps(objectOf(id, signatures...), &reflection.PatternPropCheck{Source: "^x_", Value: pattern})
	}
	checks := []string{"validate", "validationErrors"}
	families, typed := []string{"parseClone", "parseMutate", "parseCompact"}, []string{"parseClone", "parseCompact"}
	mutate, encode := []string{"parseMutate"}, []string{"prepareForJsonClone"}
	runAskFirstRows(t, []askFirstRow{
		{name: "a pattern before a transforming catch-all", rt: patterned("o1", str, index(str, date)), families: families, want: []string{"re0.test(pk0)", "if(re0.test(k0)){"}},
		{name: "a pattern before a transforming catch-all, typed input", rt: patterned("o1", str, index(str, date)), typedInput: true, families: typed, want: []string{"re0.test(pk0)", "if(re0.test(k0)){"}},
		{name: "a pattern before a plain catch-all", rt: patterned("o2", big, index(str, num)), families: families, want: []string{"re0.test(pk0)", "if(re0.test(k0)){"}},
		{name: "a pattern before a template key", rt: patterned("o13", big, index(key, date)), families: families, want: []string{`re0=new RegExp("^x_")`, "if(re0.test(k0)){", "if(re1.test(k0)){", "throw utl.invalid('never'"}},
		{name: "two catch-alls", rt: objectOf("o3", index(str, date), index(str, big)), families: families, want: []string{"new Date("}, wantNo: []string{"BigInt("}},
		{name: "two catch-alls, typed input", rt: objectOf("o3", index(str, date), index(str, big)), typedInput: true, families: typed, want: []string{"new Date("}, wantNo: []string{"BigInt("}},
		{name: "a catch-all no key reaches", rt: objectOf("o4", index(str, date), index(str, &reflection.RunType{ID: "y1", Kind: reflection.KindInfer})), families: families, want: []string{"new Date("}},
		{name: "a pattern that allows anything", rt: patterned("o5", anything, prop("", "a", false, num)), families: append(checks, mutate...), want: []string{"function "}, wantNo: []string{"RegExp", "re0"}},
		{name: "a template key beside a string key, typed input", rt: objectOf("o6", index(key, num), index(str, num)), typedInput: true, families: typed, want: []string{"if(re0.test(k0)){", "r0[k0]=el0;continue}", "r0[k0]=el1}"}},
		{name: "a plain arm before a working one", rt: objectOf("o7", index(key, anything), index(str, date)), families: mutate, want: []string{"if(re0.test(k0))continue;let el1="}},
		{name: "a plain arm before the refusal", rt: objectOf("o8", index(key, anything)), families: mutate, want: []string{"if(re0.test(k0))continue;throw utl.invalid('never'"}},
		{name: "absent keys alone", rt: objectOf("o9", index(key, absent), index(str, absent)), families: encode, wantNo: []string{"re0", "for("}},
		{name: "an absent arm before the raw copy", rt: objectOf("o10", index(key, absent)), families: encode, want: []string{"if(re0.test(k0))continue;_r[k0]=v[k0]}"}},
		{name: "a working arm before an absent catch-all", rt: objectOf("o12", index(key, big), index(str, absent)), families: encode, want: []string{"if(re0.test(k0)){_r[k0]=v[k0].toString()}}return"}},
	})
	// A data-only value holds no key a signature misses, so scriptc copies none and the arm has nothing to keep from.
	walker := NewWalker(objectOf("o11", index(key, absent)), "prepareForJsonClone", PrepareForJsonCloneEmitter{})
	walker.Profile, walker.Typed, walker.FamilyTag = scriptcProfile(), true, FamilyByKey("prepareForJsonClone").Settings.Tag
	if js := compileText(walker).all().js; strings.Contains(js, "re0") {
		t.Errorf("want no guard under scriptc, got %s", js)
	}
}

func TestObjectAndListChecks_RefuseWhatNoDataIs(t *testing.T) {
	str, symbol := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "y1", Kind: reflection.KindSymbol}
	patterned := withPatternProps(objectOf("o1", prop("", "a", false, str)), &reflection.PatternPropCheck{Source: "^x_", Value: symbol})
	named := objectOf("o2", prop("", "a", false, str))
	named.PropNames = []*reflection.RunType{symbol}
	holding := func(id string, least, most float64) *reflection.RunType {
		return withContains(arrayOf(id, str), &reflection.ContainsCheck{Child: symbol, Min: least, Max: most})
	}
	set := withContains(collectionOf("c1", reflection.SubKindSet, str), &reflection.ContainsCheck{Child: symbol, Min: 1, Max: 2})
	validate, errors, parse := []string{"validate"}, []string{"validationErrors"}, []string{"parseClone"}
	runAskFirstRows(t, []askFirstRow{
		{name: "pattern", rt: patterned, families: validate, want: []string{"{if(re0.test(pk0))return false}return true"}},
		{name: "pattern", rt: patterned, families: errors, want: []string{"{if(re0.test(pk0)){nRT(pth,er,'object',undefined,{name:'patternProperties',formatPath:['pattern'],val:'^x_'});break}}"}},
		{name: "pattern", rt: patterned, families: parse, want: []string{"{if(re0.test(pk0))throw "}},
		{name: "names", rt: named, families: validate, want: []string{"for(const pk0 in o)return false;return true"}},
		{name: "names", rt: named, families: errors, want: []string{"for(const pk0 in v){nRT(pth,er,'object',undefined,{name:'propertyNames',"}},
		{name: "names", rt: named, families: parse, want: []string{"for(const pk0 in v){throw "}},
		{name: "contains", rt: holding("h1", 1, -1), families: validate, want: []string{"&&false"}},
		{name: "contains", rt: holding("h1", 1, -1), families: errors, want: []string{"formatPath:['minContains'],val:1}"}},
		{name: "contains", rt: holding("h1", 1, -1), families: parse, want: []string{"if(0<1)throw "}},
		{name: "contains, none needed", rt: holding("h2", 0, -1), families: validate, wantNo: []string{"&&false"}},
		{name: "contains, none needed", rt: holding("h2", 0, -1), families: errors, wantNo: []string{"minContains"}},
		{name: "contains, none needed", rt: holding("h2", 0, -1), families: parse, wantNo: []string{"if(0<"}},
		{name: "contains, some allowed", rt: holding("h4", 0, 2), families: errors, wantNo: []string{"Contains"}},
		{name: "contains in a Set", rt: set, families: validate, want: []string{"false"}},
		{name: "contains in a Set", rt: set, families: errors, want: []string{"formatPath:['minContains'],val:1}"}},
		{name: "contains in a Set", rt: set, families: parse, want: []string{"if(0<1||0>2)throw "}},
	})
}

func TestUnionGroups_BuildNoCheckOneMemberMakesPointless(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	short := formattedString("f1", "stringFormat", map[string]any{"maxLength": 5.0})
	anything, symbol := &reflection.RunType{ID: "a1", Kind: reflection.KindAny}, &reflection.RunType{ID: "y1", Kind: reflection.KindSymbol}
	trimmed := formattedString("f2", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}})
	named := func(id string, names *reflection.RunType, child *reflection.RunType) *reflection.RunType {
		object := objectOf(id, prop("", "a", false, child))
		if names != nil {
			object.PropNames = []*reflection.RunType{names}
		}
		return object
	}
	holding := func(id string, child *reflection.RunType) *reflection.RunType {
		return withContains(arrayOf(id, str), &reflection.ContainsCheck{Child: child, Min: 1, Max: -1})
	}
	families := []string{"parseClone", "parseMutate", "parseCompact"}
	runAskFirstRows(t, []askFirstRow{
		{name: "one member with no check", rt: unionOf("u1", named("o1", nil, str), named("o2", short, str)), families: families, wantNo: []string{"ctxFn0", "Eq2V"}},
		{name: "names no check needs", rt: unionOf("u2", named("o3", anything, str), named("o4", short, str)), families: families, wantNo: []string{"ctxFn0", "Eq2V"}},
		{name: "a format that only trims", rt: unionOf("u6", objectOf("o7", prop("", "a", false, trimmed)), objectOf("o8", prop("", "a", false, short))), families: families, wantNo: []string{"Eq2V", "<=5"}},
		{name: "contains anything", rt: unionOf("u3", holding("h1", anything), holding("h2", short)), families: families, want: []string{"el0.length>=1", "ctxFn0(el0)"}, wantNo: []string{"ctxFn1"}, crossDeps: []string{"Eq2V_f1"}},
		{name: "contains what no data is", rt: unionOf("u4", holding("h3", symbol), holding("h2", short)), families: families, want: []string{"if(!ctxFn0(el0))"}, wantNo: []string{"ctxFn1"}, crossDeps: []string{"Eq2V_f1"}},
	})
}

func TestUnionGroups_ReportTheChecksTheyDoNotBuild(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	big := &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	badBig := &reflection.RunType{ID: "b2", Kind: reflection.KindBigInt, FormatAnnotation: &reflection.FormatAnnotation{Name: "bigintFormat", Params: map[string]any{"min": "x"}}}
	pattern := func(source string) *reflection.RunType {
		return formattedString("f1", "stringFormat", map[string]any{"pattern": map[string]any{"source": source, "flags": ""}})
	}
	for _, row := range []struct {
		name        string
		bad, plain  *reflection.RunType
		wantedCodes []string
	}{
		{"contains bounds", withContains(arrayOf("h1", str), &reflection.ContainsCheck{Child: str, Min: 3, Max: 1}), arrayOf("h2", str), []string{diagnostics.CodeFMTInvalidParams}},
		{"unsafe pattern", pattern("^(a+)+$"), str, []string{diagnostics.CodeFMTPatternUnsafe}},
		{"bigint bound", badBig, big, []string{diagnostics.CodeFMTInvalidParams}},
	} {
		codesOf := func(rt *reflection.RunType) (codes []string) {
			walker := NewWalker(rt, "parseClone", FamilyByKey("parseClone").Emitter)
			var sink []diagnostics.Diagnostic
			walker.DiagSink = &sink
			compileText(walker)
			for _, finding := range walker.findings {
				codes = append(codes, finding.Code)
			}
			return codes
		}
		alone := codesOf(objectOf("o1", prop("", "a", false, row.bad)))
		grouped := codesOf(unionOf("u1", objectOf("o1", prop("", "a", false, row.bad)), objectOf("o2", prop("", "a", false, row.plain))))
		for _, wanted := range row.wantedCodes {
			if !slices.Contains(grouped, wanted) {
				t.Errorf("%s: want %s, got %v", row.name, wanted, grouped)
			}
		}
		if !slices.Equal(alone, grouped) {
			t.Errorf("%s: alone it reports %v, in a union %v", row.name, alone, grouped)
		}
	}
}

func TestHandledScriptcClass_BuildsTheHandlerCallAlone(t *testing.T) {
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	inner := &reflection.RunType{ID: "inner", Kind: reflection.KindObjectLiteral, TypeName: "Inner", Children: []*reflection.RunType{prop("", "at", false, big)}}
	money := &reflection.RunType{ID: "money", Kind: reflection.KindClass, TypeName: "Money", Children: []*reflection.RunType{prop("", "cents", false, big), prop("", "inner", false, inner)}}
	refs := refTableOf(big, inner, money)
	const encode, decode = "{return __rtcs_money.ser(v)}", "{return __rtcs_money.des(v)}"
	const decodeInPlace = "{v=__rtcs_money.des(v);return v}"
	for _, row := range []struct {
		familyKey, want string
		typedInput      bool
		crossDeps       []string
	}{
		{"prepareForJsonMutate", "{v=__rtcs_money.ser(v);return v}", false, nil}, {"prepareForJsonClone", encode, false, nil}, {"compactForJson", encode, false, nil},
		{"restoreFromJsonMutate", decodeInPlace, false, nil}, {"restoreFromJsonClone", decode, false, nil}, {"restoreFromJsonClone", decode, true, nil},
		{"compactFromJson", decode, false, nil}, {"compactFromJson", decode, true, nil},
		// Parse also runs the class's own validator.
		{"parseClone", "{v=__rtcs_money.des(v);if(!(Eq2V_money?.fn(v)??true))throw ", false, []string{"Eq2V_money"}},
		{"parseClone", "{const c0=__rtcs_money.des(v);if(!(mjzh_money?.fn(c0)??true))throw ", true, []string{"mjzh_money"}},
	} {
		t.Run(row.familyKey, func(t *testing.T) {
			walker := newTypedWireTestWalker(money, FamilyByKey(row.familyKey).Settings.Tag, FamilyByKey(row.familyKey).Emitter, refs)
			if !row.typedInput {
				walker.VariantOptions = nil
			}
			walker.InnerPrefix = "own_"
			walker.Profile = scriptcProfile()
			walker.ClassRegistrations = map[string]ClassRegistration{"money": {HasSerialize: true, HasDeserialize: true}}
			compiled := compileText(walker)
			if !strings.Contains(compiled.inner.js, row.want) || strings.Contains(compiled.all().js, "cents") {
				t.Errorf("want the body %q:\n%s", row.want, compiled.all().js)
			}
			if row.crossDeps == nil && compiled.lines.js != "" {
				t.Errorf("want no hoisted line, got %s", compiled.lines.js)
			}
			if !slices.Equal(walker.CrossFamilyDeps, row.crossDeps) || len(walker.RTDependencies)+len(walker.PureFnDependencies) != 0 {
				t.Errorf("want the dependencies %v alone, got %v, %v and %v", row.crossDeps, walker.CrossFamilyDeps, walker.RTDependencies, walker.PureFnDependencies)
			}
		})
	}
}

// templateKey is the key type `x_${string}`.
func templateKey() *reflection.RunType {
	return &reflection.RunType{ID: "k1", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
		"texts": []any{"x_", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindString)}}}}}
}

// Every family over pairs of value types, in the shapes where one type decides whether another's code is written.
func TestEveryFamily_BuildsNothingItDrops(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	key := templateKey()
	values := []*reflection.RunType{
		{ID: "any", Kind: reflection.KindAny}, {ID: "big", Kind: reflection.KindBigInt}, {ID: "never", Kind: reflection.KindNever}, {ID: "symbol", Kind: reflection.KindSymbol}, {ID: "undefined", Kind: reflection.KindUndefined},
		formattedString("short", "stringFormat", map[string]any{"maxLength": 5.0}),
		formattedString("trim", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}}),
	}
	index := func(key, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindIndexSignature, Index: key, Child: child}
	}
	patterned := func(pattern *reflection.RunType, members ...*reflection.RunType) *reflection.RunType {
		return withPatternProps(objectOf("root", members...), &reflection.PatternPropCheck{Source: "^q_", Value: pattern})
	}
	holding := func(id string, child *reflection.RunType) *reflection.RunType {
		return withContains(arrayOf(id, str), &reflection.ContainsCheck{Child: child, Min: 1, Max: 3})
	}
	shapes := map[string]func(first, second *reflection.RunType) *reflection.RunType{
		"two catch-alls": func(first, second *reflection.RunType) *reflection.RunType {
			return objectOf("root", index(str, first), index(str, second))
		},
		"template and string": func(first, second *reflection.RunType) *reflection.RunType {
			return objectOf("root", index(key, first), index(str, second))
		},
		"pattern and string": func(first, second *reflection.RunType) *reflection.RunType {
			return patterned(first, index(str, second))
		},
		"pattern and template": func(first, second *reflection.RunType) *reflection.RunType {
			return patterned(first, index(key, second))
		},
		"pattern and property": func(first, second *reflection.RunType) *reflection.RunType {
			return patterned(first, prop("", "a", false, second))
		},
		"map": func(first, second *reflection.RunType) *reflection.RunType {
			return collectionOf("root", reflection.SubKindMap, first, second)
		},
		"union of lists holding": func(first, second *reflection.RunType) *reflection.RunType {
			return unionOf("root", holding("h1", first), holding("h2", second))
		},
		"union of objects": func(first, second *reflection.RunType) *reflection.RunType {
			return unionOf("root", objectOf("o1", prop("", "a", false, first)), objectOf("o2", prop("", "a", false, second)))
		},
	}
	for name, shape := range shapes {
		for _, first := range values {
			for _, second := range values {
				rt := shape(first, second)
				for _, family := range Families {
					for _, scriptc := range []bool{false, true} {
						walker := NewWalker(rt, family.Key, family.Emitter)
						walker.Profile, walker.Typed, walker.FamilyTag = typedProfile(scriptc), scriptc, family.Settings.Tag
						if problem := compilePanic(walker); problem != nil {
							t.Errorf("%s of %s and %s, scriptc %v: %v", name, first.ID, second.ID, scriptc, problem)
						}
					}
				}
			}
		}
	}
}

// compilePanic is what the tree check refuses about walker's code, nil for nothing.
func compilePanic(walker *Walker) (problem any) {
	defer func() { problem = recover() }()
	clear(poppedFrames)
	compileText(walker)
	return nil
}

func TestTypedObjectArms_NeedATestForEachObjectLikeAtomic(t *testing.T) {
	ctx := &EmitContext{walker: NewWalker(&reflection.RunType{ID: "root", Kind: reflection.KindUnion}, "own_root", PrepareForJsonCloneEmitter{})}
	array, scalar := &reflection.RunType{Kind: reflection.KindArray}, &reflection.RunType{Kind: reflection.KindString}
	date := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}}
	user := &reflection.RunType{Kind: reflection.KindClass}
	for _, row := range []struct {
		name      string
		atomics   []*reflection.RunType
		typed     bool
		exclusion string
	}{
		{"none", nil, true, ""},
		{"scalar", []*reflection.RunType{scalar}, true, ""},
		{"array", []*reflection.RunType{array}, true, "!Array.isArray(v)"},
		{"array and Date", []*reflection.RunType{array, scalar, date}, true, "!Array.isArray(v)&&!(v instanceof Date)"},
		{"a class with no test", []*reflection.RunType{array, user}, false, "!Array.isArray(v)"},
	} {
		layout := FlatLayout{HasDiscriminant: true}
		for _, atomic := range row.atomics {
			layout.AtomicMembers = append(layout.AtomicMembers, FlatAtomic{Resolved: atomic})
		}
		if typed := layout.typedObjectArms(ctx); typed != row.typed {
			t.Errorf("%s: typed arms %v, want %v", row.name, typed, row.typed)
		}
		if exclusion := printsOf(layout.atomicExclusion(ctx, codenode.Argument("v"))).js; exclusion != row.exclusion {
			t.Errorf("%s: exclusion %q, want %q", row.name, exclusion, row.exclusion)
		}
	}
}

type emittedIDs struct {
	Emitter
	ids *[]string
}

func (emitter emittedIDs) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, expected CodeType) RTCode {
	*emitter.ids = append(*emitter.ids, rt.ID)
	return emitter.Emitter.EmitVisitor(rt, ctx, expected)
}

// Both encoders copy these items as they are; only the positional one compiles the item to know.
func TestEmitIterableEncode_AsksBeforeOrAfterItsChildren(t *testing.T) {
	position := 0
	refTable := refTableOf(
		&reflection.RunType{ID: "str", Kind: reflection.KindString},
		&reflection.RunType{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position, Child: makeRef("str")},
		&reflection.RunType{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
	)
	for familyKey, wantIDs := range map[string][]string{"prepareForJsonClone": {"set"}, "compactForJson": {"set", "str"}} {
		var ids []string
		walker := NewWalker(refTable["set"], familyKey, emittedIDs{FamilyByKey(familyKey).Emitter, &ids})
		walker.RefTable = refTable
		if got, want := compileText(walker).inner.js, "const a0=[];for(const e0 of v)a0.push(e0);return a0"; !strings.Contains(got, want) {
			t.Errorf("%s: want %q in %q", familyKey, want, got)
		}
		if !slices.Equal(ids, wantIDs) {
			t.Errorf("%s compiled %v, want %v", familyKey, ids, wantIDs)
		}
	}
}
