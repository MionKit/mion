package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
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
	date := func(id, name string, params map[string]any) *reflection.RunType {
		return formattedString(id, name, params)
	}
	native := func(id string, params map[string]any) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: reflection.SubKindDate,
			FormatAnnotation: &reflection.FormatAnnotation{Name: "nativeDate", Params: params}}
	}
	const isDate, dateKey, isTime, timeKey = purefnids.IsDateStringYMD, purefnids.DateStrToMs, purefnids.IsTimeStringISOTZ, purefnids.TimeStrToMs
	iso := map[string]any{"format": "ISO"}
	checks := []string{"validate", "validationErrors"}
	runAskFirstRows(t, []askFirstRow{
		{name: "date", rt: date("d1", "date", iso), families: checks, pureFns: []string{isDate}},
		{name: "date with a bound", rt: date("d2", "date", map[string]any{"format": "ISO", "min": "2020-01-01"}), families: checks, pureFns: []string{isDate, dateKey}},
		{name: "time", rt: date("t1", "time", iso), families: checks, pureFns: []string{isTime}},
		{name: "time with a bound", rt: date("t2", "time", map[string]any{"format": "ISO", "min": "10:00:00Z"}), families: checks, pureFns: []string{isTime, timeKey}},
		{name: "date-time", rt: date("dt1", "dateTime", map[string]any{"date": iso, "time": iso, "splitChar": "T"}), families: checks, pureFns: []string{isDate, isTime}},
		{name: "date-time with a bound", rt: date("dt2", "dateTime", map[string]any{"date": iso, "time": iso, "splitChar": "T", "min": "2020-01-01T00:00:00Z"}), families: checks, pureFns: []string{isDate, isTime, dateKey, timeKey}},
		{name: "Date", rt: native("n1", map[string]any{}), families: checks, wantNo: []string{">="}},
		{name: "Date with a bound", rt: native("n2", map[string]any{"min": "2020-01-01T00:00:00Z"}), families: checks, want: []string{"v.getTime() >= 1577836800000"}},
	})
}

func TestMergedProps_AskWhoTransformsBeforeTheGuards(t *testing.T) {
	str, num, big := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}, &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	short := formattedString("f1", "stringFormat", map[string]any{"maxLength": 5.0})
	encoders := []string{"prepareForJsonMutate", "prepareForJsonClone", "compactForJson"}
	runAskFirstRows(t, []askFirstRow{
		{name: "none transforms", rt: unionOf("u1", objectOf("o1", prop("", "a", false, short), prop("", "x", false, big)), objectOf("o2", prop("", "a", false, num), prop("", "y", false, str))), families: encoders, wantNo: []string{"typeof v.a", "[0, "}},
		{name: "one transforms", rt: unionOf("u2", objectOf("o3", prop("", "a", false, big)), objectOf("o4", prop("", "a", false, short))), families: encoders, want: []string{"typeof v.a === 'bigint'", "[1, v.a]"}, crossDeps: []string{"Eq2V_f1"}},
	})
}

func TestIndexLoops_CompileOnlyTheArmsTheyWrite(t *testing.T) {
	str, num, big := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}, &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	index := func(child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: child}
	}
	patterned := func(id string, pattern *reflection.RunType, signatures ...*reflection.RunType) *reflection.RunType {
		object := objectOf(id, signatures...)
		object.PatternProps = []*reflection.PatternPropCheck{{Source: "^x_", Value: pattern}}
		return object
	}
	families := []string{"parseClone", "parseMutate", "parseCompact"}
	runAskFirstRows(t, []askFirstRow{
		{name: "pattern behind a transforming catch-all", rt: patterned("o1", str, index(date)), families: families, want: []string{"re0.test(pk0)"}, wantNo: []string{"re0.test(k0)"}},
		{name: "pattern behind a plain catch-all", rt: patterned("o2", big, index(num)), families: families, want: []string{"re0.test(pk0)"}, wantNo: []string{"re0.test(k0)"}},
		{name: "two catch-alls", rt: objectOf("o3", index(date), index(big)), families: families, want: []string{"new Date("}, wantNo: []string{"BigInt("}},
		{name: "a catch-all no key reaches", rt: objectOf("o4", index(date), index(&reflection.RunType{ID: "y1", Kind: reflection.KindInfer})), families: families, want: []string{"new Date("}},
		{name: "a pattern that allows anything", rt: patterned("o5", &reflection.RunType{ID: "a1", Kind: reflection.KindAny}, prop("", "a", false, num)),
			families: []string{"validate", "validationErrors", "parseMutate"}, want: []string{"function "}, wantNo: []string{"RegExp", "re0"}},
	})
}

func TestObjectAndListChecks_RefuseWhatNoDataIs(t *testing.T) {
	str, symbol := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "y1", Kind: reflection.KindSymbol}
	patterned, named := objectOf("o1", prop("", "a", false, str)), objectOf("o2", prop("", "a", false, str))
	patterned.PatternProps = []*reflection.PatternPropCheck{{Source: "^x_", Value: symbol}}
	named.PropNames = []*reflection.RunType{symbol}
	holding := func(id string, least float64) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: str,
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: symbol, Min: least, Max: -1}}}}
	}
	validate, errors, parse := []string{"validate"}, []string{"validationErrors"}, []string{"parseClone"}
	runAskFirstRows(t, []askFirstRow{
		{name: "pattern", rt: patterned, families: validate, want: []string{"{if (re0.test(pk0)) return false;}return true"}},
		{name: "pattern", rt: patterned, families: errors, want: []string{"{if (re0.test(pk0)) {nRT(pth,er,'object',undefined,{name:'patternProperties',formatPath:['pattern'],val:'^x_'});break;}}"}},
		{name: "pattern", rt: patterned, families: parse, want: []string{"{if (re0.test(pk0)) throw "}},
		{name: "names", rt: named, families: validate, want: []string{"for (const pk0 in o) return false;return true"}},
		{name: "names", rt: named, families: errors, want: []string{"for (const pk0 in v) {nRT(pth,er,'object',undefined,{name:'propertyNames',"}},
		{name: "names", rt: named, families: parse, want: []string{"for (const pk0 in v) {throw "}},
		{name: "contains", rt: holding("h1", 1), families: validate, want: []string{"&& false"}},
		{name: "contains", rt: holding("h1", 1), families: errors, want: []string{"formatPath:['minContains'],val:1}"}},
		{name: "contains", rt: holding("h1", 1), families: parse, want: []string{"if (0 < 1) throw "}},
		{name: "contains, none needed", rt: holding("h2", 0), families: validate, wantNo: []string{"&& false"}},
		{name: "contains, none needed", rt: holding("h2", 0), families: errors, wantNo: []string{"minContains"}},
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
		return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: str,
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: child, Min: 1, Max: -1}}}}
	}
	families := []string{"parseClone", "parseMutate", "parseCompact"}
	runAskFirstRows(t, []askFirstRow{
		{name: "one member with no check", rt: unionOf("u1", named("o1", nil, str), named("o2", short, str)), families: families, wantNo: []string{"ctxFn0", "Eq2V"}},
		{name: "names no check needs", rt: unionOf("u2", named("o3", anything, str), named("o4", short, str)), families: families, wantNo: []string{"ctxFn0", "Eq2V"}},
		{name: "a format that only trims", rt: unionOf("u6", objectOf("o7", prop("", "a", false, trimmed)), objectOf("o8", prop("", "a", false, short))), families: families, wantNo: []string{"Eq2V", "<= 5"}},
		{name: "contains anything", rt: unionOf("u3", holding("h1", anything), holding("h2", short)), families: families, want: []string{"el0.length >= 1", "ctxFn0(el0)"}, wantNo: []string{"ctxFn1"}, crossDeps: []string{"Eq2V_f1"}},
		{name: "contains what no data is", rt: unionOf("u4", holding("h3", symbol), holding("h2", short)), families: families, want: []string{"if (!ctxFn0(el0))"}, wantNo: []string{"ctxFn1"}, crossDeps: []string{"Eq2V_f1"}},
		{name: "a member no value fits", rt: unionOf("u5", named("o5", short, holding("h3", symbol)), named("o6", short, holding("h2", short))), families: families, want: []string{"if (!(ctxFn0(el0) && ctxFn1(el0.a)))"}, wantNo: []string{"ctxFn2"}, crossDeps: []string{"Eq2V_f1"}},
	})
}

// A wrong yes would drop a check.
func TestChecksNothing_OnlyWhereAFormatEmitsNoTest(t *testing.T) {
	for _, row := range []struct {
		rt   *reflection.RunType
		want bool
	}{
		{formattedString("f1", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}}), true},
		{formattedString("f2", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}, "minLength": 1.0}), false},
		{formattedString("f3", "uuid", map[string]any{}), false},
		{&reflection.RunType{Kind: reflection.KindNumber, FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"float": true, "isCurrency": true}}}, true},
		{&reflection.RunType{Kind: reflection.KindNumber, FormatAnnotation: &reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"integer": true}}}, false},
	} {
		emitter, ok := formats.LookupForRunType(row.rt)
		if !ok {
			t.Fatalf("no emitter for %s", row.rt.FormatAnnotation.Name)
		}
		if got := formats.ChecksNothing(emitter, row.rt.FormatAnnotation); got != row.want {
			t.Errorf("%s %v: %v, want %v", row.rt.FormatAnnotation.Name, row.rt.FormatAnnotation.Params, got, row.want)
		}
		ctx := &EmitContext{walker: NewWalker(row.rt, "val_x", ValidateEmitter{})}
		if check := parseFormatCheck(row.rt, ctx, codenode.Argument("v")); row.want && check != nil {
			t.Errorf("%s %v claims no test but emits %s", row.rt.FormatAnnotation.Name, row.rt.FormatAnnotation.Params, check.Src())
		}
	}
}

func TestUnionGroups_ReportTheChecksTheyDoNotBuild(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	impossible := &reflection.RunType{ID: "h1", Kind: reflection.KindArray, Child: str,
		SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: str, Min: 3, Max: 1}}}}
	plain := &reflection.RunType{ID: "h2", Kind: reflection.KindArray, Child: str}
	walker := NewWalker(unionOf("u1", objectOf("o1", prop("", "a", false, impossible)), objectOf("o2", prop("", "a", false, plain))), "parseClone", FamilyByKey("parseClone").Emitter)
	var sink []diagnostics.Diagnostic
	walker.DiagSink = &sink
	compileText(walker)
	if len(walker.findings) != 1 || walker.findings[0].Code != diagnostics.CodeFMTInvalidParams {
		t.Errorf("want the contradiction reported once, got %v", walker.findings)
	}
}

func TestHandledScriptcClass_BuildsTheHandlerCallAlone(t *testing.T) {
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	inner := &reflection.RunType{ID: "inner", Kind: reflection.KindObjectLiteral, TypeName: "Inner", Children: []*reflection.RunType{prop("", "at", false, big)}}
	money := &reflection.RunType{ID: "money", Kind: reflection.KindClass, TypeName: "Money", Children: []*reflection.RunType{prop("", "cents", false, big), prop("", "inner", false, inner)}}
	refs := refTableOf(big, inner, money)
	const encode, decode = " __rtcs_money.ser(v)", " __rtcs_money.des(v)"
	for _, row := range []struct {
		familyKey, want string
		crossDeps       int
	}{
		{"prepareForJsonMutate", encode, 0}, {"prepareForJsonClone", encode, 0}, {"compactForJson", encode, 0},
		{"restoreFromJsonMutate", decode, 0}, {"restoreFromJsonClone", decode, 0}, {"compactFromJson", decode, 0},
		{"parseClone", decode, 1},
	} {
		for _, typedInput := range []bool{false, true} {
			t.Run(row.familyKey, func(t *testing.T) {
				walker := newTypedWireTestWalker(money, FamilyByKey(row.familyKey).Settings.Tag, FamilyByKey(row.familyKey).Emitter, refs)
				if !typedInput {
					walker.VariantOptions = nil
				}
				walker.InnerPrefix = "own_"
				walker.Profile = scriptcProfile()
				walker.ClassRegistrations = map[string]ClassRegistration{"money": {HasSerialize: true, HasDeserialize: true}}
				compiled := compileText(walker)
				if !strings.Contains(compiled.inner.js, row.want) || strings.Contains(compiled.all().js, "cents") {
					t.Errorf("want %q and no member code:\n%s", row.want, compiled.all().js)
				}
				if row.crossDeps == 0 && compiled.lines.js != "" {
					t.Errorf("want no hoisted line, got %s", compiled.lines.js)
				}
				if len(walker.CrossFamilyDeps) != row.crossDeps || len(walker.RTDependencies) != 0 {
					t.Errorf("want %d cross-family dependencies alone, got %v and %v", row.crossDeps, walker.CrossFamilyDeps, walker.RTDependencies)
				}
			})
		}
	}
}

// Every family over pairs of value types, in the shapes where one type decides whether another's code is written.
func TestEveryFamily_BuildsNothingItDrops(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	key := &reflection.RunType{ID: "k1", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
		"texts": []any{"x_", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindString)}}}}}
	values := []*reflection.RunType{
		{ID: "any", Kind: reflection.KindAny}, {ID: "big", Kind: reflection.KindBigInt}, {ID: "never", Kind: reflection.KindNever}, {ID: "symbol", Kind: reflection.KindSymbol},
		formattedString("short", "stringFormat", map[string]any{"maxLength": 5.0}),
		formattedString("trim", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}}),
	}
	index := func(key, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindIndexSignature, Index: key, Child: child}
	}
	patterned := func(pattern *reflection.RunType, members ...*reflection.RunType) *reflection.RunType {
		object := objectOf("root", members...)
		object.PatternProps = []*reflection.PatternPropCheck{{Source: "^q_", Value: pattern}}
		return object
	}
	holding := func(id string, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: str,
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: child, Min: 1, Max: 3}}}}
	}
	shapes := map[string]func(a, b *reflection.RunType) *reflection.RunType{
		"two catch-alls": func(a, b *reflection.RunType) *reflection.RunType {
			return objectOf("root", index(str, a), index(str, b))
		},
		"template and string": func(a, b *reflection.RunType) *reflection.RunType {
			return objectOf("root", index(key, a), index(str, b))
		},
		"pattern and string":   func(a, b *reflection.RunType) *reflection.RunType { return patterned(a, index(str, b)) },
		"pattern and template": func(a, b *reflection.RunType) *reflection.RunType { return patterned(a, index(key, b)) },
		"pattern and property": func(a, b *reflection.RunType) *reflection.RunType { return patterned(a, prop("", "a", false, b)) },
		"map": func(a, b *reflection.RunType) *reflection.RunType {
			return collectionOf("root", reflection.SubKindMap, a, b)
		},
		"union of lists holding": func(a, b *reflection.RunType) *reflection.RunType {
			return unionOf("root", holding("h1", a), holding("h2", b))
		},
		"union of objects": func(a, b *reflection.RunType) *reflection.RunType {
			return unionOf("root", objectOf("o1", prop("", "a", false, a)), objectOf("o2", prop("", "a", false, b)))
		},
	}
	for name, shape := range shapes {
		for _, a := range values {
			for _, b := range values {
				rt := shape(a, b)
				for _, family := range Families {
					for _, scriptc := range []bool{false, true} {
						walker := NewWalker(rt, family.Key, family.Emitter)
						walker.Profile, walker.Typed, walker.FamilyTag = typedProfile(scriptc), scriptc, family.Settings.Tag
						if problem := compilePanic(walker); problem != nil {
							t.Errorf("%s of %s and %s, scriptc %v: %v", name, a.ID, b.ID, scriptc, problem)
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
	array := FlatAtomic{Resolved: &reflection.RunType{Kind: reflection.KindArray}}
	date := FlatAtomic{Resolved: &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}}}
	scalar, user := FlatAtomic{Resolved: &reflection.RunType{Kind: reflection.KindString}}, FlatAtomic{Resolved: &reflection.RunType{Kind: reflection.KindClass}}
	for _, row := range []struct {
		atomic FlatAtomic
		test   objectTest
		want   string
	}{
		{array, objectTestArray, "!Array.isArray(v)"},
		{date, objectTestBuiltin, "!(v instanceof Date)"},
		{scalar, objectTestUnneeded, ""},
		{user, objectTestNone, ""},
	} {
		if got := row.atomic.objectTest(); got != row.test {
			t.Errorf("%v: test %v, want %v", row.atomic.Resolved.Kind, got, row.test)
		}
		layout := FlatLayout{HasDiscriminant: true, AtomicMembers: []FlatAtomic{row.atomic}}
		if got := printsOf(layout.atomicExclusion(codenode.Argument("v"))).js; got != row.want {
			t.Errorf("%v: exclusion %q, want %q", row.atomic.Resolved.Kind, got, row.want)
		}
	}
}
