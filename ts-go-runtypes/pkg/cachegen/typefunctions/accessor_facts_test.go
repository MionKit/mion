package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// factContext is a typed-input walk under way: v is an argument, i0 and k0 are its first counter and key.
func factContext(refTable map[string]*reflection.RunType) (ctx *EmitContext, v, counter, key *codenode.Accessor) {
	walker := newTypedWireTestWalker(&reflection.RunType{ID: "root", Kind: reflection.KindAny}, "prs", ParseEmitter{strategy: parseStrategyClone}, refTable)
	walker.localVarCounters = map[string]int{}
	v = codenode.Argument("v")
	ctx = walker.getEmitContext(v)
	return ctx, v, ctx.counter("i"), ctx.key("k", v)
}

// nonNullRead is `<read>!`, as an index loop reads its value.
func nonNullRead(ctx *EmitContext, obj, key *codenode.Accessor) *codenode.Accessor {
	return indexRead(obj, &reflection.RunType{Kind: reflection.KindIndexSignature}, ctx, key)
}

// TestMapChecks_BindOnlyWhatTheCheckReads: a check that never reads its key or value leaves no dead `const`.
func TestMapChecks_BindOnlyWhatTheCheckReads(t *testing.T) {
	refTable := refTableOf(&reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "nev", Kind: reflection.KindNever})
	for _, row := range []struct {
		name, familyKey, key, value string
		// taken is how many `k` and `val` locals the walk already gave out.
		taken int
		want  string
	}{
		{"never key", "validate", "nev", "str", 0,
			"{\nconst rk0 = false;\nif (!(rk0)) return false;\nconst val0 = entry0[1];\nconst rv0 = typeof val0 === 'string';\nif (!(rv0)) return false;\n}"},
		{"never value", "validate", "str", "nev", 0,
			"{\nconst k0 = entry0[0];\nconst rk0 = typeof k0 === 'string';\nif (!(rk0)) return false;\nconst rv0 = false;\nif (!(rv0)) return false;\n}"},
		{"never key, ten taken", "validate", "nev", "str", 10,
			"{\nconst rk0 = false;\nif (!(rk0)) return false;\nconst val10 = entry0[1];\nconst rv0 = typeof val10 === 'string';\nif (!(rv0)) return false;\n}"},
		{"never value, ten taken", "validate", "str", "nev", 10,
			"{\nconst k10 = entry0[0];\nconst rk0 = typeof k10 === 'string';\nif (!(rk0)) return false;\nconst rv0 = false;\nif (!(rv0)) return false;\n}"},
		{"never key", "validationErrors", "nev", "str", 0,
			"{nRT(pth,er,'never',[{key:i0,failed:'mapKey'}]);const val0 = entry0[1];if (typeof val0 !== 'string') nRT(pth,er,'string',[{key:i0,failed:'mapValue'}]);i0++;}"},
		{"never value", "validationErrors", "str", "nev", 0,
			"{const k0 = entry0[0];if (typeof k0 !== 'string') nRT(pth,er,'string',[{key:i0,failed:'mapKey'}]);nRT(pth,er,'never',[{key:i0,failed:'mapValue'}]);i0++;}"},
		{"never key, ten taken", "validationErrors", "nev", "str", 10,
			"{nRT(pth,er,'never',[{key:i0,failed:'mapKey'}]);const val10 = entry0[1];if (typeof val10 !== 'string') nRT(pth,er,'string',[{key:i0,failed:'mapValue'}]);i0++;}"},
		{"never value, ten taken", "validationErrors", "str", "nev", 10,
			"{const k10 = entry0[0];if (typeof k10 !== 'string') nRT(pth,er,'string',[{key:i0,failed:'mapKey'}]);nRT(pth,er,'never',[{key:i0,failed:'mapValue'}]);i0++;}"},
	} {
		t.Run(row.familyKey+"/"+row.name, func(t *testing.T) {
			walker := NewWalker(mapOf(row.key, row.value, nil), "f_map", FamilyByKey(row.familyKey).Emitter)
			walker.RefTable = refTable
			for range row.taken {
				walker.nextLocalVar("k")
				walker.nextLocalVar("val")
			}
			if code := compileText(walker).inner; !strings.Contains(code, "for (const entry0 of v.entries()) "+row.want) {
				t.Errorf("want the loop body %q in:\n%s", row.want, code)
			}
		})
	}
}

// TestBrandValue_CastsAReadBareAndTheRestInParens has a row per kind of value, each with its exact typed text.
func TestBrandValue_CastsAReadBareAndTheRestInParens(t *testing.T) {
	brand := &reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}}
	ctx, v, counter, key := factContext(refTableOf(brand))
	owner := &reflection.RunType{ID: "own", Kind: reflection.KindObjectLiteral}
	field, quoted, asserted := v.Member("a", true), v.Member("a b", false), nonNullRead(ctx, v, key)
	for _, row := range []struct {
		name  string
		value *codenode.Node
		want  string
	}{
		{"argument", v.Node(), "v as T_brand"},
		{"local", codenode.Element("el0", v).Node(), "el0 as T_brand"},
		{"member", field.Node(), "v.a as T_brand"},
		{"quoted key", quoted.Node(), "v['a b'] as T_brand"},
		{"quoted key holding ]", v.Member("a]b", false).Node(), "(v['a]b'] as T_brand)"},
		{"quoted key holding [", v.Member("a[b", false).Node(), "(v['a[b'] as T_brand)"},
		{"member of a quoted key holding ]", v.Member("a]b", false).Member("c", true).Node(), "(v['a]b'].c as T_brand)"},
		{"position", v.At(0).Node(), "v[0] as T_brand"},
		{"item", v.Index(counter).Node(), "v[i0] as T_brand"},
		{"item at a cast key", v.Index(key.View("", ctx.walker.tsAnn(" as `${number}`"))).Node(), "v[k0 as `${number}`] as T_brand"},
		{"last item", v.FromEnd(1).Node(), "v[(v.length - 1)] as T_brand"},
		{"last item of a member", field.FromEnd(1).Node(), "v.a[(v.a.length - 1)] as T_brand"},
		{"last item of an item", v.At(0).FromEnd(1).Node(), "(v[0][(v[0].length - 1)] as T_brand)"},
		{"last item of a quoted key", quoted.FromEnd(1).Node(), "(v['a b'][(v['a b'].length - 1)] as T_brand)"},
		{"last item of a member of an item", v.Index(counter).Member("a", true).FromEnd(2).Node(), "(v[i0].a[(v[i0].a.length - 2)] as T_brand)"},
		{"asserted", asserted.Node(), "(v[k0]! as T_brand)"},
		{"member of an asserted read", asserted.Member("a", true).Node(), "(v[k0]!.a as T_brand)"},
		{"member of a cast", castTS(owner, v, ctx).Member("a", true).Node(), "((v as T_own).a as T_brand)"},
		{"unwrapped", field.Unwrapped().Node(), "v.a as T_brand"},
		{"unwrapped, asserted", asserted.Unwrapped().Node(), "(v[k0]! as T_brand)"},
		{"unwrapped, last item of an item", v.At(0).Unwrapped().FromEnd(1).Node(), "(v[0][(v[0].length - 1)] as T_brand)"},
		{"member replaced", field.Replaced("b", v.At(1)).Node(), "v.a as T_brand"},
		{"member of an asserted read replaced", asserted.Replaced("b", v.At(1)).Node(), "(v[k0]! as T_brand)"},
		{"call", codenode.Code("ctxFn0(", v, ")"), "(ctxFn0(v) as T_brand)"},
	} {
		if got := TsText(brandValue(makeRef("brand"), RTCode{Node: row.value, Type: CodeE}, ctx).Node.Src()); got != row.want {
			t.Errorf("%s: got %s, want %s", row.name, got, row.want)
		}
	}
}

// TestTypedParse_BrandedKeyHoldingABracketKeepsItsParens is the whole object literal of the one odd key a type can hold.
func TestTypedParse_BrandedKeyHoldingABracketKeepsItsParens(t *testing.T) {
	brand := &reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}}
	property := func(name string, safe bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindProperty, Name: name, IsSafeName: safe, Child: makeRef("brand")}
	}
	root := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{property("a", true), property("a b", false), property("a]b", false)}}
	code := TsText(compileText(newTypedWireTestWalker(root, "prs", ParseEmitter{strategy: parseStrategyClone}, refTableOf(brand, root))).inner)
	if want := "const r0: T_obj = {a:v.a as T_brand,'a b':v['a b'] as T_brand,'a]b':(v['a]b'] as T_brand)};"; !strings.Contains(code, want) {
		t.Errorf("want %q in:\n%s", want, code)
	}
}

// TestTypedParse_AFormatCheckBindsAReadOnce: the check reads the value several times, so anything but a name gets a local.
func TestTypedParse_AFormatCheckBindsAReadOnce(t *testing.T) {
	short := &reflection.RunType{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 5}}}
	object := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{{Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("short")}}}
	list := &reflection.RunType{ID: "arr", Kind: reflection.KindArray, Child: makeRef("short")}
	for _, row := range []struct {
		root *reflection.RunType
		want string
	}{
		{object, "const res0 = v.a;if (!((res0.length <= 5 ||"},
		{list, "utl.kindOf(el0));if (!((el0.length <= 5 ||"},
	} {
		code := TsText(compileText(newTypedWireTestWalker(row.root, "prs", ParseEmitter{strategy: parseStrategyClone}, refTableOf(short, object, list))).inner)
		if !strings.Contains(code, row.want) {
			t.Errorf("%s: want %q in:\n%s", row.root.ID, row.want, code)
		}
	}
}

// TestBindUnionWire_BindsAllButAName: TypeScript narrows a name as it is, everything else gets a local.
func TestBindUnionWire_BindsAllButAName(t *testing.T) {
	for _, row := range []struct {
		name string
		wire func(ctx *EmitContext, v, counter, key *codenode.Accessor) *codenode.Accessor
		want string
	}{
		{"argument", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor { return v }, ""},
		{"local", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor {
			return codenode.Element("el0", v.At(0))
		}, ""},
		{"counter", func(_ *EmitContext, _, counter, _ *codenode.Accessor) *codenode.Accessor { return counter }, ""},
		{"key", func(_ *EmitContext, _, _, key *codenode.Accessor) *codenode.Accessor { return key }, ""},
		{"unwrapped name", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor { return v.Unwrapped() }, ""},
		{"name with a member replaced", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor {
			return v.Replaced("a", v.At(1))
		}, ""},
		{"member", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor { return v.Member("a", true) }, "const uw0 = v.a;"},
		{"position", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor { return v.At(0) }, "const uw0 = v[0];"},
		{"item", func(_ *EmitContext, v, counter, _ *codenode.Accessor) *codenode.Accessor { return v.Index(counter) }, "const uw0 = v[i0];"},
		{"last item", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor { return v.FromEnd(1) }, "const uw0 = v[(v.length - 1)];"},
		{"asserted", func(ctx *EmitContext, v, _, key *codenode.Accessor) *codenode.Accessor {
			return nonNullRead(ctx, v, key)
		}, "const uw0 = v[k0]!;"},
		{"cast name", func(ctx *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor {
			return castTS(&reflection.RunType{ID: "own"}, v, ctx)
		}, "const uw0 = (v as T_own);"},
		{"unwrapped member", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor {
			return v.Member("a", true).Unwrapped()
		}, "const uw0 = v.a;"},
		{"member with a member replaced", func(_ *EmitContext, v, _, _ *codenode.Accessor) *codenode.Accessor {
			return v.Member("a", true).Replaced("b", v)
		}, "const uw0 = v.a;"},
	} {
		ctx, v, counter, key := factContext(nil)
		wire := row.wire(ctx, v, counter, key)
		var body codeBuilder
		bound := bindUnionWire(wire, ctx, &body)
		if got := TsText(body.nodes.Done().Src()); got != row.want || (bound == wire) != (row.want == "") {
			t.Errorf("%s: wrote %q and reads %s, want %q", row.name, got, bound.Text(), row.want)
		}
	}
}

// TestDepValExpr_AssertsAReadInBrackets: only under typedInput, and never twice.
func TestDepValExpr_AssertsAReadInBrackets(t *testing.T) {
	ctx, v, counter, key := factContext(nil)
	for _, row := range []struct {
		name string
		read *codenode.Accessor
		want string
	}{
		{"argument", v, "v"},
		{"member", v.Member("a", true), "v.a"},
		{"quoted key", v.Member("a b", false), "v['a b']!"},
		{"position", v.At(1), "v[1]!"},
		{"item", v.Index(counter), "v[i0]!"},
		{"last item", v.FromEnd(1), "v[(v.length - 1)]!"},
		{"member of an item", v.Index(counter).Member("a", true), "v[i0].a"},
		{"asserted already", nonNullRead(ctx, v, key), "v[k0]!"},
		{"unwrapped item", v.Index(counter).Unwrapped(), "v[i0]!"},
	} {
		if got := TsText(ctx.depValExpr(row.read).Text()); got != row.want {
			t.Errorf("%s: got %s, want %s", row.name, got, row.want)
		}
	}
	ctx.walker.VariantOptions = nil
	if item := v.Index(counter); ctx.depValExpr(item) != item {
		t.Error("an item is asserted without typedInput")
	}
}

// TestTypedUnionPrepare_AssertsAMemberReadOnce: `(v as T_p).inner` never narrows, so its tag read takes a `!`,
// and an optional member that has one gets no second.
func TestTypedUnionPrepare_AssertsAMemberReadOnce(t *testing.T) {
	property := func(name, child string, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(child)}
	}
	object := func(id string, properties ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: properties}
	}
	union := func(id string, members ...string) *reflection.RunType {
		rt := &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, member := range members {
			rt.Children = append(rt.Children, makeRef(member))
		}
		return rt
	}
	refTable := refTableOf(
		&reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		&reflection.RunType{ID: "la", Kind: reflection.KindLiteral, Literal: "a"}, &reflection.RunType{ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		object("ia", property("k", "la", false), property("at", "date", false)), object("ib", property("k", "lb", false)),
		union("inner", "ia", "ib"),
		object("oa", property("k", "la", false), property("must", "inner", false)), object("ob", property("k", "lb", false), property("may", "inner", true)),
		union("outer", "oa", "ob"),
	)
	for _, row := range []struct {
		rootID string
		wants  []string
	}{
		{"inner", []string{"if ((typeof v === 'object' && v !== null && v.k === 'a')) return ctxFn0(v);"}},
		{"outer", []string{
			"if ((typeof ((v as T_oa).must as object | null) === 'object' && (v as T_oa).must !== null && (v as T_oa).must!.k === 'a')) return ctxFn0(v);",
			"if ((typeof ((v as T_ob).may! as object | null) === 'object' && (v as T_ob).may! !== null && (v as T_ob).may!.k === 'a')) return ctxFn4(v);"}},
	} {
		walker := newTypedWireTestWalker(refTable[row.rootID], "pjs", PrepareForJsonCloneEmitter{}, refTable)
		walker.VariantOptions = nil
		walker.Profile = scriptcProfile()
		code := TsText(compileText(walker).all())
		for _, want := range row.wants {
			if !strings.Contains(code, want) {
				t.Errorf("%s: want %q in:\n%s", row.rootID, want, code)
			}
		}
		if strings.Contains(code, "!!") {
			t.Errorf("%s: a read is asserted twice:\n%s", row.rootID, code)
		}
	}
}
