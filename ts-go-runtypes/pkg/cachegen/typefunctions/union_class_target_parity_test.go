package typefunctions

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// free is the one user class missing from classParityRegistrations.
func classParityTypes() []*reflection.RunType {
	object := func(id string, props ...string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: makeRefs(props...)}
	}
	class := func(id string, props ...string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindClass, TypeName: "Class_" + id, Children: makeRefs(props...)}
	}
	return []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "null", Kind: reflection.KindNull},
		{ID: "obj", Kind: reflection.KindObject},
		{ID: "list", Kind: reflection.KindArray, Child: makeRef("str")},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		lifetimeProperty("n", "n", "str", false),
		lifetimeProperty("m", "m", "str", false),
		lifetimeProperty("nOpt", "n", "str", true),
		{ID: "undef", Kind: reflection.KindUndefined},
		{ID: "strUndef", Kind: reflection.KindUnion, Children: makeRefs("str", "undef"), SafeUnionChildren: makeRefs("str", "undef")},
		lifetimeProperty("mUndef", "m", "strUndef", false),
		{ID: "index", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")},
		object("point", "n"),
		object("note", "m"),
		object("loose", "nOpt"),
		object("rec", "index"),
		object("recM", "m", "index"),
		class("tick", "n"),
		class("tock", "n"),
		class("wide", "n", "m"),
		class("gap", "n", "mUndef"),
		class("money", "n"),
		class("free", "n"),
	}
}

func makeRefs(ids ...string) []*reflection.RunType {
	refs := make([]*reflection.RunType, len(ids))
	for i, id := range ids {
		refs[i] = makeRef(id)
	}
	return refs
}

var classParityRegistrations = map[string]ClassRegistration{
	"tick": {HasDeserialize: true}, "tock": {}, "wide": {HasDeserialize: true}, "gap": {HasDeserialize: true}, "money": {HasSerialize: true, HasDeserialize: true},
}

func classParityLayout(members string, form wireForm, scriptc bool) (FlatLayout, *EmitContext) {
	refs := makeRefs(strings.Fields(members)...)
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: refs, SafeUnionChildren: refs}
	family := "prepareForJsonClone"
	if form == wireCompact {
		family = "compactForJson"
	}
	walker := NewWalker(union, "fn_uni", FamilyByKey(family).Emitter)
	walker.FamilyTag = FamilyByKey(family).Settings.Tag
	walker.RefTable = refTableOf(append(classParityTypes(), union)...)
	walker.Typed = true
	walker.Profile = typedProfile(scriptc)
	if scriptc {
		walker.ClassRegistrations = classParityRegistrations
	}
	walker.pushStack(union)
	ctx := walker.getEmitContext(codenode.Argument("v"))
	return wireUnionOf(union, ctx, form), ctx
}

// TestClaimedBefore_ReadsTheTryOrder: the numbers follow the union's own order, the arms the order they are tried in.
func TestClaimedBefore_ReadsTheTryOrder(t *testing.T) {
	_, ctx := classParityLayout("wide tick", wireKeyed, true)
	for _, children := range []string{"wide tick", "tick wide"} {
		for tried, want := range map[string]bool{"wide tick": false, "tick wide": true} {
			union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: makeRefs(strings.Fields(children)...), SafeUnionChildren: makeRefs(strings.Fields(tried)...)}
			layout := wireUnionOf(union, ctx, wireKeyed)
			wide := layout.AtomicMembers[slices.Index(strings.Fields(tried), "wide")]
			if got := layout.claimedBefore(wide, ctx); got != want {
				t.Errorf("children %s, tried %s: `wide` is claimed before its arm: %v, want %v", children, tried, got, want)
			}
		}
	}
}

// want is the native arms in order: `=` marks an exact-class arm, `*` a member copied as plain data.
var classParityRows = []struct{ members, want string }{
	{"tick rec", "=tick rec tick*"},
	{"rec tick", "=tick rec tick*"},
	{"tick obj", "=tick obj tick*"},
	{"tick point", "tick*"},
	{"point tick", "tick*"},
	{"tick loose", "tick*"},
	{"tick note", "tick"},
	{"tick recM", "recM tick*"},
	{"tick null", "null tick"},
	{"tick str list date", "str list date tick"},
	{"date point", "date"},
	{"date rec tick", "=tick date rec tick*"},
	{"tick tock", "=tock tick* tock*"},
	{"tick wide", "=wide tick* wide"},
	{"wide tick", "wide tick*"},
	{"point gap", "gap*"},
	{"gap tick", "=tick gap* tick*"},
	{"free tick", "=tick free* tick*"},
	{"free point", "free*"},
	{"free rec", "rec free*"},
	{"money point", "money"},
	{"money rec", "=money rec money"},
}

func TestUnionClassArms_SameMemberOnEveryTarget(t *testing.T) {
	for _, form := range []wireForm{wireKeyed, wireCompact} {
		for _, row := range classParityRows {
			name := row.members + " form " + strconv.Itoa(int(form))
			node, nodeCtx := classParityLayout(row.members, form, false)
			native, ctx := classParityLayout(row.members, form, true)
			if got, want := layoutShape(native), layoutShape(node); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: native layout %v, node's %v", name, got, want)
			}
			for _, member := range node.AtomicMembers {
				if takesPlainValues(member.Resolved, node.memberTypes(), nodeCtx) {
					t.Errorf("%s: the Node target copies %s as plain data", name, member.Resolved.ID)
				}
			}
			_, arms := native.atomicEncodeDispatch(codenode.Argument("v"), ctx)
			var got []string
			for _, arm := range arms {
				id := arm.Member.Resolved.ID
				switch {
				case arm.Guard.Src() == "__rtcsIs_"+id+"(v)":
					id = "=" + id
				case takesPlainValues(arm.Member.Resolved, native.memberTypes(), ctx):
					id += "*"
				}
				got = append(got, id)
			}
			if strings.Join(got, " ") != row.want {
				t.Errorf("%s: arms %q, want %q", name, strings.Join(got, " "), row.want)
			}
		}
	}
}

// layoutShape is what decides the wire.
func layoutShape(layout FlatLayout) []any {
	shape := []any{layout.NeedsDiscriminator, layout.PositionalMerged}
	for _, member := range layout.AtomicMembers {
		shape = append(shape, member.Resolved.ID, member.WireIndex)
	}
	for _, member := range layout.ObjectMembers {
		shape = append(shape, member.Resolved.ID)
	}
	for _, prop := range layout.MergedProps {
		shape = append(shape, prop.Name, prop.NeedsDiscriminator)
	}
	return shape
}

// The bundled routes' client is plain JS, where no import brings the check.
func TestUnionClassArms_PlainJSNamesNoCheck(t *testing.T) {
	layout, ctx := classParityLayout("tick rec", wireKeyed, true)
	ctx.walker.Typed = false
	_, arms := layout.atomicEncodeDispatch(codenode.Argument("v"), ctx)
	for _, arm := range arms {
		if strings.Contains(arm.Guard.Src(), "__rtcsIs_") {
			t.Errorf("plain JS calls a check it cannot import: %s", arm.Guard.Src())
		}
	}
}

func TestDataReadCode_CopiesDeclaredKeys(t *testing.T) {
	for _, row := range []struct {
		members string
		form    wireForm
		want    string
	}{
		{"tick point", wireKeyed, "const asData0=function(a:any):W_tick{const d0=a as D_tick;return {n:d0.n}};"},
		{"free point", wireKeyed, "const asData0=function(a:any):W_free{const d0=a as T_free;return {n:d0.n}};"},
		{"tick point", wireCompact, "const asData0=function(a:any){const d0=a as D_tick;return [d0.n]};"},
	} {
		layout, ctx := classParityLayout(row.members, row.form, true)
		code := unionPrepareForJsonCloneCode(ctx.walker.RefTable["uni"], ctx, ctx.Accessor(), layout)
		printed, _ := codenode.PrintAs(code.Node, codenode.TS)
		if !strings.Contains(printed, "asData0(v)") {
			t.Errorf("%s: no data read in\n%s", row.members, printed)
		}
		got := ""
		for _, line := range ctx.walker.declarations.ordered {
			text, _ := codenode.PrintAs(line.Node(), codenode.TS)
			got += text + ";"
		}
		if !strings.Contains(got, row.want) {
			t.Errorf("%s: want %s in\n%s", row.members, row.want, got)
		}
	}
}
