package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// factContext is a typed-input walk whose first counter prints i0 and first key k0.
func factContext(refTable map[string]*reflection.RunType) (ctx *EmitContext, v, counter, key *codenode.Accessor) {
	walker := newTypedWireTestWalker(&reflection.RunType{ID: "root", Kind: reflection.KindAny}, "prs", ParseEmitter{strategy: parseStrategyClone}, refTable)
	v = codenode.Argument("v")
	ctx = walker.getEmitContext(v)
	return ctx, v, ctx.counter("i"), ctx.key("k", v)
}

// TestMapChecks_BindOnlyWhatTheCheckReads: a check that reads no key or value leaves no dead `const`, and a key that no
// value passes leaves no loop. A key's check may throw, so it runs before a value is refused.
func TestMapChecks_BindOnlyWhatTheCheckReads(t *testing.T) {
	refTable := refTableOf(&reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "nev", Kind: reflection.KindNever},
		&reflection.RunType{ID: "any", Kind: reflection.KindAny})
	for _, row := range []struct {
		name, familyKey, key, value string
		want                        string
	}{
		{"never key", "validate", "nev", "str", "{return (v instanceof Map && v.size === 0)}"},
		{"never value", "validate", "str", "nev", "if (!(typeof k0 === 'string')) return false;\nif (!(false)) return false;\n}"},
		{"any key", "validate", "any", "str",
			"for (const entry0 of v.entries()) {\nconst val0 = entry0[1];\nif (!(typeof val0 === 'string')) return false;\n}"},
		{"any value", "validate", "str", "any",
			"for (const entry0 of v.entries()) {\nconst k0 = entry0[0];\nif (!(typeof k0 === 'string')) return false;\n}"},
		{"never key", "validationErrors", "nev", "str",
			"for (const entry0 of v.entries()) {nRT(pth,er,'never',[{key:i0,failed:'mapKey'}]);const val0 = entry0[1];if (typeof val0 !== 'string') nRT(pth,er,'string',[{key:i0,failed:'mapValue'}]);i0++;}"},
		{"never value", "validationErrors", "str", "nev",
			"for (const entry0 of v.entries()) {const k0 = entry0[0];if (typeof k0 !== 'string') nRT(pth,er,'string',[{key:i0,failed:'mapKey'}]);nRT(pth,er,'never',[{key:i0,failed:'mapValue'}]);i0++;}"},
	} {
		t.Run(row.familyKey+"/"+row.name, func(t *testing.T) {
			walker := NewWalker(mapOf(row.key, row.value, nil), "f_map", FamilyByKey(row.familyKey).Emitter)
			walker.RefTable = refTable
			if code := compileText(walker).inner; !strings.Contains(code.js, row.want) {
				t.Errorf("want %q in:\n%s", row.want, code)
			}
		})
	}
}

func TestBrandValue_CastsAReadBareAndTheRestInParens(t *testing.T) {
	brand := &reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}}
	ctx, v, counter, key := factContext(refTableOf(brand))
	owner := &reflection.RunType{ID: "own", Kind: reflection.KindObjectLiteral}
	field, quoted, asserted := v.Member("a", true), v.Member("a b", false), ctx.nonNull(v.Index(key))
	for _, row := range []struct {
		name  string
		value *codenode.Node
		want  string
	}{
		{"argument", v.Node(), "v as T_brand"},
		{"quoted key", quoted.Node(), "v['a b'] as T_brand"},
		{"quoted key holding ]", v.Member("a]b", false).Node(), "(v['a]b'] as T_brand)"},
		{"item", v.Index(counter).Node(), "v[i0] as T_brand"},
		{"last item", v.FromEnd(1).Node(), "v[(v.length - 1)] as T_brand"},
		{"last item of an item", v.At(0).FromEnd(1).Node(), "(v[0][(v[0].length - 1)] as T_brand)"},
		{"asserted", asserted.Node(), "(v[k0]! as T_brand)"},
		{"member of a cast", castTS(owner, v, ctx).Member("a", true).Node(), "((v as T_own).a as T_brand)"},
		{"unwrapped", field.Unwrapped().Node(), "v.a as T_brand"},
		{"unwrapped, asserted", asserted.Unwrapped().Node(), "(v[k0]! as T_brand)"},
		{"unwrapped, last item of an item", v.At(0).Unwrapped().FromEnd(1).Node(), "(v[0][(v[0].length - 1)] as T_brand)"},
		{"member replaced", field.Replaced("b", v.At(1)).Node(), "v.a as T_brand"},
		{"call", codenode.Code("ctxFn0(", v, ")"), "(ctxFn0(v) as T_brand)"},
	} {
		if got := printsOf(brandValue(makeRef("brand"), RTCode{Node: row.value, Type: CodeE}, ctx).Node).ts; got != row.want {
			t.Errorf("%s: got %s, want %s", row.name, got, row.want)
		}
	}
	ctx.walker.Typed = false
	for _, value := range []*codenode.Node{field.Node(), codenode.Code("ctxFn0(", v, ")")} {
		if got := brandValue(makeRef("brand"), RTCode{Node: value, Type: CodeE}, ctx).Node; got != value {
			t.Errorf("untyped code changes %s to %s", value.Src(), got.Src())
		}
	}
}

// TestBindUnionWire_BindsAllButAName: TypeScript narrows a name as it is.
func TestBindUnionWire_BindsAllButAName(t *testing.T) {
	ctx, v, _, key := factContext(nil)
	field := v.Member("a", true)
	for _, row := range []struct {
		name string
		wire *codenode.Accessor
		want string
	}{
		{"argument", v, ""},
		{"unwrapped name", v.Unwrapped(), ""},
		{"name with a member replaced", v.Replaced("a", field), ""},
		{"member", field, "const uw0 = v.a;"},
		{"asserted", ctx.nonNull(v.Index(key)), "const uw1 = v[k0]!;"},
		{"cast name", castTS(&reflection.RunType{ID: "own"}, v, ctx), "const uw2 = (v as T_own);"},
	} {
		var body codeBuilder
		bound := bindUnionWire(row.wire, ctx, &body)
		if got := printsOf(body.nodes.Done()).ts; got != row.want || (bound == row.wire) != (row.want == "") {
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
		{"item", v.Index(counter), "v[i0]!"},
		{"asserted already", ctx.nonNull(v.Index(key)), "v[k0]!"},
		{"unwrapped item", v.Index(counter).Unwrapped(), "v[i0]!"},
	} {
		if got := printsOf(ctx.depValExpr(row.read).Node()).ts; got != row.want {
			t.Errorf("%s: got %s, want %s", row.name, got, row.want)
		}
	}
	ctx.walker.VariantOptions = nil
	if item := v.Index(counter); ctx.depValExpr(item) != item {
		t.Error("an item is asserted without typedInput")
	}
}
