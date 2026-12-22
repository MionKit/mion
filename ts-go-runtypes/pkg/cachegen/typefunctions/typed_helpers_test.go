package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Untyped output gets the JavaScript alone, with no mark left in it.
func TestSharedHelpers_WriteTheirTypeInTypedOutputOnly(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	named := &reflection.RunType{ID: "o1", Kind: reflection.KindObjectLiteral}
	unnamed := &reflection.RunType{Kind: reflection.KindString}
	formatted := &reflection.RunType{ID: "f1", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "x"}}
	inherited := &reflection.RunType{ID: "i1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "toString", Optional: true, Child: str},
	}}
	numberKeyed := &reflection.RunType{Kind: reflection.KindIndexSignature, Index: &reflection.RunType{Kind: reflection.KindNumber}, Child: str}
	key := codenode.Key("k0", nil)
	typedInput := []string{constants.TypedInputOption}
	rows := []struct {
		name    string
		options []string
		build   func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node
		js, ts  string
	}{
		{"typedTargetAnn", nil, func(ctx *EmitContext, _ *codenode.Accessor) *codenode.Node {
			return codenode.Code("x", typedTargetAnn(str, ctx))
		}, "x", "x: T_s1"},
		{"typedTargetAnn, no name", nil, func(ctx *EmitContext, _ *codenode.Accessor) *codenode.Node {
			return codenode.Code("x", typedTargetAnn(unnamed, ctx), typedTargetAnn(nil, ctx))
		}, "x", "x"},
		{"asTypeOfCode", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return asTypeOfCode(str, expr(v, ".slice()"), ctx).Node
		}, "v.slice()", "v.slice() as T_s1"},
		{"castTS", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return castTS(str, v.Member("a", true), ctx).Member("b", true).Node()
		}, "v.a.b", "(v.a as T_s1).b"},
		{"castTS, no name", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return castTS(unnamed, castTS(nil, v, ctx), ctx).Node()
		}, "v", "v"},
		{"formatValExpr", typedInput, func(ctx *EmitContext, _ *codenode.Accessor) *codenode.Node {
			return ctx.formatValExpr(formatted).Node()
		}, "(v)", "(v as string)"},
		{"indexKey", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return v.Index(indexKey(numberKeyed, ctx, key)).Node()
		}, "v[k0]", "v[k0 as `${number}`]"},
		{"untypedKindsGuard", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return untypedKindsGuard(ctx, jsonArray, v)
		}, "Array.isArray(v)", "Array.isArray((v as unknown))"},
		{"classRebuild", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			var builder codeBuilder
			builder.classRebuild(named, ctx, textNode("cs"), v)
			return builder.done(CodeS).Node
		}, "if (cs.deserialize) v = cs.deserialize(v); else {const ci0 = utl.newClassInstance(cs);v = ci0}",
			"if (cs.deserialize) v = cs.deserialize(v); else {const ci0: any = utl.newClassInstance(cs);v = ci0}"},
		{"cloneObjectInitCast", nil, func(ctx *EmitContext, _ *codenode.Accessor) *codenode.Node {
			return cloneObjectInitCast(textNode("{a:1}"), inherited, ctx)
		}, "{a:1}", "{a:1} as unknown as T_i1"},
		{"cloneObjectInitCast, no inherited name", nil, func(ctx *EmitContext, _ *codenode.Accessor) *codenode.Node {
			return cloneObjectInitCast(textNode("{a:1}"), named, ctx)
		}, "{a:1}", "{a:1}"},
	}
	for _, row := range rows {
		for _, typed := range []bool{false, true} {
			walker := NewWalker(named, "ruk_o1", RemoveUnknownKeysEmitter{})
			walker.FamilyTag, walker.Typed = "ruk", typed
			walker.VariantOptions = map[string]bool{}
			for _, option := range row.options {
				walker.VariantOptions[option] = true
			}
			v := codenode.Argument("v")
			printed := row.build(walker.getEmitContext(v), v).Src()
			want := row.js
			if typed {
				want = row.ts
				if js := JsText(printed); js != row.js {
					t.Errorf("%s: JS %q, want %q", row.name, js, row.js)
				}
				printed = TsText(printed)
			}
			if printed != want {
				t.Errorf("%s (typed %v): %q, want %q", row.name, typed, printed, want)
			}
		}
	}
}

// Only the unknown keys families write `any` themselves so far; the clone families leave it to the parser.
func TestObjectCopy_TakesItsAnyFromTheCaller(t *testing.T) {
	props := []safePropEmit{{name: "a", isSafeName: true, code: expr("1"), dropUndefined: true}}
	walker := NewWalker(&reflection.RunType{ID: "o1", Kind: reflection.KindObjectLiteral}, "pjs_o1", PrepareForJsonCloneEmitter{})
	walker.FamilyTag, walker.Typed = "pjs", true
	ctx := walker.getEmitContext(codenode.Argument("v"))
	for want, copied := range map[string]RTCode{
		"const _r={a:1};":      buildSafeObjectCloneCode(nil, props, ctx),
		"const _r: any={a:1};": buildTypedObjectCloneCode(nil, copyType(nil, ctx), props, ctx),
	} {
		if got := TsText(copied.Node.Src()); !strings.HasPrefix(got, want) {
			t.Errorf("%q, want it to start with %q", got, want)
		}
	}
}

func TestLocalTypeSetters_KeepATypeNotCode(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	for _, typed := range []bool{false, true} {
		walker := NewWalker(str, "val_s1", ValidateEmitter{})
		walker.Typed = typed
		ctx := walker.getEmitContext(codenode.Argument("v"))
		setTypeLocal(str, codenode.Element("k0", nil), ctx)
		setIterableItemType(true, iterableTypeArgs([]*reflection.RunType{str, num}, ctx), codenode.Element("ci0", nil), ctx)
		setIterableItemType(false, iterableTypeArgs([]*reflection.RunType{str}, ctx), codenode.Element("ci1", nil), ctx)
		setIterableItemType(true, iterableTypeArgs([]*reflection.RunType{nil, num}, ctx), codenode.Element("ci2", nil), ctx)
		for name, want := range map[string]string{"k0": ": T_s1", "ci0": ": [T_s1, T_n1]", "ci1": ": T_s1", "ci2": ""} {
			if !typed {
				want = ""
			}
			if got := TsText(codenode.Annotation(walker.localVarTypes[name], false).Src()); got != want {
				t.Errorf("%s (typed %v): %q, want %q", name, typed, got, want)
			}
		}
	}
}
