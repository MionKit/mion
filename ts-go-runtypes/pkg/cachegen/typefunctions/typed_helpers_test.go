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
	branded := &reflection.RunType{ID: "b1", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{named}}
	readonlyList := &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Readonly: true, Child: str}
	null := &reflection.RunType{ID: "n1", Kind: reflection.KindNull}
	nullValued := &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: null}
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
		{"rawKeyCopy", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return rawKeyCopy(codenode.Element("r0", nil), v, key, ctx)
		}, "r0[k0] = v[k0];", "(r0 as unknown as Record<string, unknown>)[k0] = (v as unknown as Record<string, unknown>)[k0];"},
		{"asWireCode", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return asWireCode(named, expr(v, ".x"), ctx).Node
		}, "v.x", "v.x as W_o1"},
		{"typedArrayTargetAnn, readonly", nil, func(ctx *EmitContext, _ *codenode.Accessor) *codenode.Node {
			return codenode.Code("x", typedArrayTargetAnn(readonlyList, ctx))
		}, "x", "x: T_a1[number][]"},
		{"bindWireLocal", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return v.Index(key).As(bindWireLocal(str, codenode.Element("el0", nil), ctx), 0).Node()
		}, "v[k0]", "v[k0] as W_s1"},
		{"bindWireLocal, branded", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return v.Index(key).As(bindWireLocal(branded, codenode.Element("el0", nil), ctx), 0).Node()
		}, "v[k0]", "v[k0] as T_b1"},
		{"wireIndexRead, may be null", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return wireIndexRead(v, nullValued, ctx, key).Node()
		}, "v[k0]", "v[k0] as W_n1"},
		{"requiredReadAccessor, may be null", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			ctx.walker.mergedViews = map[*codenode.Accessor]bool{v: true}
			return requiredReadAccessor(v, v.Member("a", true), null, ctx).Node()
		}, "v.a", "v.a as W_n1"},
		{"brandValue, direct read", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return brandValue(branded, expr(v.Member("a", true)), ctx).Node
		}, "v.a", "v.a as T_b1"},
		{"brandValue, expression", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return brandValue(branded, expr("f(", v, ")"), ctx).Node
		}, "f(v)", "(f(v) as T_b1)"},
		{"emitTypedWireLooseFallbackCode", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			read, _ := emitTypedWireLooseFallbackCode(v, ctx, func(tmp *codenode.Accessor) RTCode {
				return RTCode{Node: codenode.Code(tmp, " = 1"), Type: CodeS}
			})
			return read.prologue
		}, "let u0 = v;u0 = 1;", "let u0: any = v;u0 = 1;"},
		{"bindBareObjectWire", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			_, prologue := bindBareObjectWire(named, v, FlatLayout{AtomicMembers: make([]FlatAtomic, 1)}, ctx)
			return prologue
		}, "const obj0 = v;", "const obj0: Exclude<W_o1, string | number | boolean | null> = v;"},
		{"narrowObjectMember", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			_, prologue := narrowObjectMember(ctx, v, FlatObject{Resolved: named}, FlatLayout{HasDiscriminant: true, ObjectMembers: make([]FlatObject, 2)})
			return prologue
		}, "const om0 = v;", "const om0: W_o1 = v;"},
		{"nullOrWire", nil, func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return codenode.Cast(v.Node(), nullOrWire(named, ctx), 0)
		}, "v", "v as null | W_o1"},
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

func TestObjectCopy_WritesItsOwnType(t *testing.T) {
	props := []safePropEmit{{name: "a", isSafeName: true, code: expr("1"), dropUndefined: true}}
	object := &reflection.RunType{ID: "o1", Kind: reflection.KindObjectLiteral}
	for _, row := range []struct {
		tag       string
		emitter   Emitter
		of        *reflection.RunType
		typed     bool
		copyStart string
	}{
		{"pjs", PrepareForJsonCloneEmitter{}, object, true, "const _r: W_o1={a:1};"},
		{"pjs", PrepareForJsonCloneEmitter{}, nil, true, "const _r: any={a:1};"},
		{"pjs", PrepareForJsonCloneEmitter{}, nil, false, "const _r={a:1};"},
		{"cj", CompactForJsonEmitter{}, object, true, "const _r: C_o1={a:1};"},
	} {
		walker := NewWalker(object, row.tag+"_o1", row.emitter)
		walker.FamilyTag, walker.Typed = row.tag, row.typed
		copied := buildSafeObjectCloneCode(row.of, props, walker.getEmitContext(codenode.Argument("v")))
		if got := TsText(copied.Node.Src()); !strings.HasPrefix(got, row.copyStart) {
			t.Errorf("%s (typed %v): %q, want it to start with %q", row.tag, row.typed, got, row.copyStart)
		}
	}
}

// A loose body has no wire type to cast to: its result is `any`.
func TestEncodedCode_CastsInATypedEncoderBodyOnly(t *testing.T) {
	named := &reflection.RunType{ID: "o1", Kind: reflection.KindObjectLiteral}
	looseRoot := &reflection.RunType{ID: "u1", Kind: reflection.KindUnion, Children: []*reflection.RunType{named}}
	for _, row := range []struct {
		root  *reflection.RunType
		typed bool
		want  string
	}{{named, true, "[0,v] as W_o1"}, {named, false, "[0,v]"}, {looseRoot, true, "[0,v]"}} {
		walker := NewWalker(row.root, "pjs_"+row.root.ID, PrepareForJsonCloneEmitter{})
		walker.FamilyTag, walker.Typed = "pjs", row.typed
		v := codenode.Argument("v")
		if got := TsText(encodedCode(named, expr("[0,", v, "]"), walker.getEmitContext(v)).Node.Src()); got != row.want {
			t.Errorf("root %s (typed %v): %q, want %q", row.root.ID, row.typed, got, row.want)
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
		bindWireLocal(num, codenode.Element("el0", nil), ctx)
		wire, _ := bindBareObjectWire(str, ctx.accessor, FlatLayout{AtomicMembers: make([]FlatAtomic, 1)}, ctx)
		member, _ := narrowObjectMember(ctx, wire, FlatObject{Resolved: num}, FlatLayout{HasDiscriminant: true, ObjectMembers: make([]FlatObject, 2)})
		for name, want := range map[string]string{"k0": ": T_s1", "ci0": ": [T_s1, T_n1]", "ci1": ": T_s1", "ci2": "",
			"el0": ": W_n1", wire.Text(): ": Exclude<W_s1, string | number | boolean | null>", member.Text(): ": W_n1"} {
			if !typed {
				want = ""
			}
			if got := TsText(codenode.Annotation(walker.localVarTypes[name], false).Src()); got != want {
				t.Errorf("%s (typed %v): %q, want %q", name, typed, got, want)
			}
		}
	}
}

func TestRestoredObject_WritesItsOwnType(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	object := func(id string, members ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: members}
	}
	loose := func(of *reflection.RunType) *reflection.RunType {
		of.PatternProps = []*reflection.PatternPropCheck{{Source: "^x_", Key: str, Value: str}}
		return of
	}
	inherited := &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "toString", Optional: true, Child: str}
	index := &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: str}
	class := &reflection.RunType{ID: "c1", Kind: reflection.KindClass, TypeName: "Acc"}
	for _, row := range []struct {
		name    string
		of      *reflection.RunType
		tag     string
		records bool
		ts      string
	}{
		{"its own type", object("o1"), "rjs", false, "const r0: T_o1 = {a:1};"},
		{"an index signature in one pass", object("o1", index), "rjs", false, "const r0: any = {a:1};"},
		{"an index signature", object("o1", index), "rjs", true, "const r0: T_o1 = {a:1};"},
		{"an optional inherited name", object("o1", inherited), "rjs", false, "const r0: T_o1 = {a:1} as unknown as T_o1;"},
		{"pattern keys", loose(object("o1")), "rjs", true, "const r0: any = {a:1};"},
		{"pattern keys and an optional inherited name", loose(object("o1", inherited)), "rjs", true, "const r0 = {a:1} as unknown as T_o1;"},
		{"a registered class", class, "rjs", false, "const r0: D_c1 = {a:1};"},
		{"parse", object("o1", index), "prs", false, "const r0: any = {a:1};"},
		{"compact restore", object("o1", index), "cjr", false, "const r0: any = {a:1};"},
	} {
		for _, typed := range []bool{true, false} {
			walker := NewWalker(row.of, row.tag+"_x", RestoreFromJsonCloneEmitter{})
			walker.FamilyTag, walker.Typed, walker.Profile = row.tag, typed, scriptcProfile()
			walker.ClassRegistrations = map[string]ClassRegistration{"c1": {}}
			got := restoredObject(codenode.Element("r0", nil), []RTCode{expr("a:1")}, row.of, walker.getEmitContext(codenode.Argument("v")), row.records).Src()
			want := "const r0 = {a:1};"
			if typed {
				if JsText(got) != want {
					t.Errorf("%s: JS %q, want %q", row.name, JsText(got), want)
				}
				got, want = TsText(got), row.ts
			}
			if got != want {
				t.Errorf("%s (typed %v): %q, want %q", row.name, typed, got, want)
			}
		}
	}
}
