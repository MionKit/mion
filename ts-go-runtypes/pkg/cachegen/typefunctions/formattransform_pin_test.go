package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// formatTransformDump is `root`, one object reaching every format transform arm, `lower`, a formatted string at the
// root, `noop`, a type with no transform (a Map of plain strings), and `partial`, an object whose last member the family cannot walk.
func formatTransformDump() protocol.Dump {
	position0, position1 := 0, 1
	property := func(id, name, child string, optional bool, flags ...string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional,
			Child: makeRef(child), Flags: flags}
	}
	member := func(id, name, child string, flags ...string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindProperty, Name: name, IsSafeName: true, Child: makeRef(child), Flags: flags}
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "lower", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"transform": map[string]any{"lowercase": true}}}},
		{ID: "trim", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"transform": map[string]any{"trim": true}}}},
		{ID: "override", Kind: reflection.KindString, Overrides: map[string]string{"formatTransform": "cfnabc"}},
		{ID: "fn", Kind: reflection.KindFunction},
		property("pReq", "a", "lower", false),
		property("pOpt", "b", "trim", true),
		property("pNoSetter", "c", "lower", false, reflection.FlagAccessorNoSetter),
		property("pCallable", "cb", "fn", false),
		// A user class skips its no-setter member and writes the others.
		member("mNoSetter", "fixed", "lower", reflection.FlagAccessorNoSetter),
		member("mName", "name", "trim"),
		{ID: "user", Kind: reflection.KindClass, TypeName: "User", Children: []*reflection.RunType{makeRef("mNoSetter"), makeRef("mName")}},
		property("pUser", "user", "user", false),
		// An array of objects holding an array: nested loop locals.
		{ID: "tags", Kind: reflection.KindArray, Child: makeRef("lower")},
		property("pTags", "tags", "tags", false),
		{ID: "item", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pReq"), makeRef("pTags")}},
		{ID: "items", Kind: reflection.KindArray, Child: makeRef("item")},
		property("pItems", "items", "items", false),
		{ID: "tmOpt", Kind: reflection.KindTupleMember, Position: &position0, Optional: true, Child: makeRef("lower")},
		{ID: "tmRest", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("trim")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tmOpt"), makeRef("tmRest")}},
		property("pTup", "tup", "tup", false),
		// A named child renders its own entry and a dependency call.
		{ID: "named", Kind: reflection.KindObjectLiteral, TypeName: "Named", Children: []*reflection.RunType{makeRef("pReq")}},
		property("pNamed", "named", "named", false),
		property("pOverride", "ovr", "override", false),
		// A union and a Map reach their formatted strings.
		{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("lower"), makeRef("num")}},
		property("pUni", "uni", "uni", false),
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("lower")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		property("pMap", "map", "map", false),
		{ID: "mvPlain", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("str")},
		{ID: "mapPlain", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mvPlain")}},
		property("pMapPlain", "map", "mapPlain", false),
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pReq"), makeRef("pOpt"), makeRef("pNoSetter"),
			makeRef("pCallable"), makeRef("pUser"), makeRef("pItems"), makeRef("pTup"), makeRef("pNamed"), makeRef("pOverride"), makeRef("pUni"),
			makeRef("pMap")}},
		property("pPlain", "x", "str", false),
		{ID: "noop", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pPlain"), makeRef("pMapPlain")}},
		// An array with no element type is a kind the family refuses: the walk latches unsupported there.
		{ID: "odd", Kind: reflection.KindArray},
		property("pOdd", "odd", "odd", false),
		{ID: "partial", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pReq"), makeRef("pItems"), makeRef("pOdd")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

// TestFormatTransform_PinnedOutput pins the family's bytes over every arm, so the node conversion is proven where the
// suites do not reach.
func TestFormatTransform_PinnedOutput(t *testing.T) {
	roots := []ExtraRoot{{ID: "root"}, {ID: "lower"}, {ID: "noop"}}
	for _, tc := range []struct {
		name string
		opts RenderOpts
		want string
	}{
		{"both", RenderOpts{EmitMode: constants.EmitBoth}, pinnedFormatTransformBoth},
		{"ts", RenderOpts{EmitMode: constants.EmitTS}, pinnedFormatTransformTS},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := joinEntries(t, FamilyByKey("formatTransform").Collect(formatTransformDump(), tc.opts, roots))
			if got != tc.want {
				t.Errorf("format transform output changed, got:\n%s", got)
			}
		})
	}
}

const pinnedFormatTransformBoth = `init('mzca_lower','string','function mzca_lower(v){if(typeof v===\'string\'){v=v.toLowerCase()}return v}return mzca_lower',,,,function g_mzca_lower(utl){function mzca_lower(v){if(typeof v==='string'){v=v.toLowerCase()}return v}return mzca_lower});
init('mzca_map','Map','function mzca_map(v){if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]===\'string\'){e0[1]=e0[1].toLowerCase()}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}return mzca_map',,,,function g_mzca_map(utl){function mzca_map(v){if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=e0[1].toLowerCase()}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}return mzca_map});
init('mzca_mapPlain','Map',,true);
init('mzca_named','Named','function mzca_named(v){if(typeof v===\'object\'&&v!==null&&!Array.isArray(v)){if(typeof v.a===\'string\'){v.a=v.a.toLowerCase()}}return v}return mzca_named',,,,function g_mzca_named(utl){function mzca_named(v){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.toLowerCase()}}return v}return mzca_named});
init('mzca_noop','objectLiteral',,true);
init('mzca_override','string','const f=utl.usePureFn(\'cfnabc\');return(v)=>f(v)',,,['cfnabc'],function g_mzca_override(utl){const f=utl.usePureFn('cfnabc');return(v)=>f(v)});
init('mzca_user','User','function mzca_user(v){if(typeof v===\'object\'&&v!==null&&!Array.isArray(v)){if(typeof v.name===\'string\'){v.name=v.name.trim()}}return v}return mzca_user',,,,function g_mzca_user(utl){function mzca_user(v){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.name==='string'){v.name=v.name.trim()}}return v}return mzca_user});
init('mzca_root','objectLiteral','const mzca_user=utl.getRT(\'mzca_user\');const mzca_named=utl.getRT(\'mzca_named\');const mzca_override=utl.getRT(\'mzca_override\');const mzca_map=utl.getRT(\'mzca_map\');function mzca_root(v){if(typeof v===\'object\'&&v!==null&&!Array.isArray(v)){if(typeof v.a===\'string\'){v.a=v.a.toLowerCase()}if(v.b!==undefined){if(typeof v.b===\'string\'){v.b=v.b.trim()}}if(Object.prototype.propertyIsEnumerable.call(v,\'c\')){if(typeof v.c===\'string\'){v.c=v.c.toLowerCase()}}v.user=mzca_user.fn(v.user);if(Array.isArray(v.items)){for(let i0=0;i0<v.items.length;i0++){if(typeof v.items[i0]===\'object\'&&v.items[i0]!==null&&!Array.isArray(v.items[i0])){if(typeof v.items[i0].a===\'string\'){v.items[i0].a=v.items[i0].a.toLowerCase()}if(Array.isArray(v.items[i0].tags)){for(let i1=0;i1<v.items[i0].tags.length;i1++){if(typeof v.items[i0].tags[i1]===\'string\'){v.items[i0].tags[i1]=v.items[i0].tags[i1].toLowerCase()}}}}}}if(Array.isArray(v.tup)){if(v.tup[0]!==undefined){if(typeof v.tup[0]===\'string\'){v.tup[0]=v.tup[0].toLowerCase()}}for(let i2=1;i2<v.tup.length;i2++){if(typeof v.tup[i2]===\'string\'){v.tup[i2]=v.tup[i2].trim()}}}v.named=mzca_named.fn(v.named);v.ovr=mzca_override.fn(v.ovr);if(typeof v.uni===\'string\'){if(typeof v.uni===\'string\'){v.uni=v.uni.toLowerCase()}}v.map=mzca_map.fn(v.map)}return v}return mzca_root',,['mzca_user','mzca_named','mzca_override','mzca_map'],,function g_mzca_root(utl){const mzca_user=utl.getRT('mzca_user');const mzca_named=utl.getRT('mzca_named');const mzca_override=utl.getRT('mzca_override');const mzca_map=utl.getRT('mzca_map');function mzca_root(v){if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=v.a.toLowerCase()}if(v.b!==undefined){if(typeof v.b==='string'){v.b=v.b.trim()}}if(Object.prototype.propertyIsEnumerable.call(v,'c')){if(typeof v.c==='string'){v.c=v.c.toLowerCase()}}v.user=mzca_user.fn(v.user);if(Array.isArray(v.items)){for(let i0=0;i0<v.items.length;i0++){if(typeof v.items[i0]==='object'&&v.items[i0]!==null&&!Array.isArray(v.items[i0])){if(typeof v.items[i0].a==='string'){v.items[i0].a=v.items[i0].a.toLowerCase()}if(Array.isArray(v.items[i0].tags)){for(let i1=0;i1<v.items[i0].tags.length;i1++){if(typeof v.items[i0].tags[i1]==='string'){v.items[i0].tags[i1]=v.items[i0].tags[i1].toLowerCase()}}}}}}if(Array.isArray(v.tup)){if(v.tup[0]!==undefined){if(typeof v.tup[0]==='string'){v.tup[0]=v.tup[0].toLowerCase()}}for(let i2=1;i2<v.tup.length;i2++){if(typeof v.tup[i2]==='string'){v.tup[i2]=v.tup[i2].trim()}}}v.named=mzca_named.fn(v.named);v.ovr=mzca_override.fn(v.ovr);if(typeof v.uni==='string'){if(typeof v.uni==='string'){v.uni=v.uni.toLowerCase()}}v.map=mzca_map.fn(v.map)}return v}return mzca_root});
`

const pinnedFormatTransformTS = `init('mzca_lower','string','function mzca_lower(v){if(typeof v===\'string\'){v=v.toLowerCase()}return v}return mzca_lower',,,,function g_mzca_lower(_utl){function mzca_lower(v:T_lower):T_lower{if(typeof v==='string'){v=(v as string).toLowerCase() as T_lower}return v}return mzca_lower});
init('mzca_map','Map','function mzca_map(v){if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]===\'string\'){e0[1]=e0[1].toLowerCase()}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}return mzca_map',,,,function g_mzca_map(_utl){function mzca_map(v:T_map):T_map{if(v instanceof Map){const s0=Array.from(v);for(const e0 of s0){if(typeof e0[1]==='string'){e0[1]=(e0[1] as string).toLowerCase() as T_lower}}v.clear();for(const e0 of s0){v.set(e0[0],e0[1])}}return v}return mzca_map});
init('mzca_mapPlain','Map',,true);
init('mzca_named','Named','function mzca_named(v){if(typeof v===\'object\'&&v!==null&&!Array.isArray(v)){if(typeof v.a===\'string\'){v.a=v.a.toLowerCase()}}return v}return mzca_named',,,,function g_mzca_named(_utl){function mzca_named(v:T_named):T_named{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=(v.a as string).toLowerCase() as T_lower}}return v}return mzca_named});
init('mzca_noop','objectLiteral',,true);
init('mzca_override','string','const f=utl.usePureFn(\'cfnabc\');return(v)=>f(v)',,,['cfnabc'],function g_mzca_override(utl){const f=utl.usePureFn('cfnabc' as PureFnId);return(v:any):any=>f(v)});
init('mzca_user','User','function mzca_user(v){if(typeof v===\'object\'&&v!==null&&!Array.isArray(v)){if(typeof v.name===\'string\'){v.name=v.name.trim()}}return v}return mzca_user',,,,function g_mzca_user(_utl){function mzca_user(v:T_user):T_user{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.name==='string'){v.name=(v.name as string).trim() as T_trim}}return v}return mzca_user});
init('mzca_root','objectLiteral','const mzca_user=utl.getRT(\'mzca_user\');const mzca_named=utl.getRT(\'mzca_named\');const mzca_override=utl.getRT(\'mzca_override\');const mzca_map=utl.getRT(\'mzca_map\');function mzca_root(v){if(typeof v===\'object\'&&v!==null&&!Array.isArray(v)){if(typeof v.a===\'string\'){v.a=v.a.toLowerCase()}if(v.b!==undefined){if(typeof v.b===\'string\'){v.b=v.b.trim()}}if(Object.prototype.propertyIsEnumerable.call(v,\'c\')){if(typeof v.c===\'string\'){v.c=v.c.toLowerCase()}}v.user=mzca_user.fn(v.user);if(Array.isArray(v.items)){for(let i0=0;i0<v.items.length;i0++){if(typeof v.items[i0]===\'object\'&&v.items[i0]!==null&&!Array.isArray(v.items[i0])){if(typeof v.items[i0].a===\'string\'){v.items[i0].a=v.items[i0].a.toLowerCase()}if(Array.isArray(v.items[i0].tags)){for(let i1=0;i1<v.items[i0].tags.length;i1++){if(typeof v.items[i0].tags[i1]===\'string\'){v.items[i0].tags[i1]=v.items[i0].tags[i1].toLowerCase()}}}}}}if(Array.isArray(v.tup)){if(v.tup[0]!==undefined){if(typeof v.tup[0]===\'string\'){v.tup[0]=v.tup[0].toLowerCase()}}for(let i2=1;i2<v.tup.length;i2++){if(typeof v.tup[i2]===\'string\'){v.tup[i2]=v.tup[i2].trim()}}}v.named=mzca_named.fn(v.named);v.ovr=mzca_override.fn(v.ovr);if(typeof v.uni===\'string\'){if(typeof v.uni===\'string\'){v.uni=v.uni.toLowerCase()}}v.map=mzca_map.fn(v.map)}return v}return mzca_root',,['mzca_user','mzca_named','mzca_override','mzca_map'],,function g_mzca_root(utl){const mzca_user=utl.getRT<(v:T_user)=>T_user>('mzca_user')!;const mzca_named=utl.getRT<(v:T_named)=>T_named>('mzca_named')!;const mzca_override=utl.getRT<(v:T_override)=>T_override>('mzca_override')!;const mzca_map=utl.getRT<(v:T_map)=>T_map>('mzca_map')!;function mzca_root(v:T_root):T_root{if(typeof v==='object'&&v!==null&&!Array.isArray(v)){if(typeof v.a==='string'){v.a=(v.a as string).toLowerCase() as T_lower}if(v.b!==undefined){if(typeof v.b==='string'){v.b=(v.b as string).trim() as T_trim}}if(Object.prototype.propertyIsEnumerable.call(v,'c')){if(typeof v.c==='string'){v.c=(v.c as string).toLowerCase() as T_lower}}v.user=mzca_user.fn(v.user);if(Array.isArray(v.items)){for(let i0=0;i0<v.items.length;i0++){if(typeof v.items[i0]! ==='object'&&v.items[i0]!!==null&&!Array.isArray(v.items[i0]!)){if(typeof v.items[i0]!.a==='string'){v.items[i0]!.a=(v.items[i0]!.a as string).toLowerCase() as T_lower}if(Array.isArray(v.items[i0]!.tags)){for(let i1=0;i1<v.items[i0]!.tags.length;i1++){if(typeof v.items[i0]!.tags[i1]! ==='string'){v.items[i0]!.tags[i1]! =(v.items[i0]!.tags[i1]! as string).toLowerCase() as T_lower}}}}}}if(Array.isArray(v.tup)){if(v.tup[0]!==undefined){if(typeof v.tup[0]==='string'){v.tup[0]=(v.tup[0] as string).toLowerCase() as T_lower}}for(let i2=1;i2<v.tup.length;i2++){if(typeof v.tup[i2]! ==='string'){v.tup[i2]! =(v.tup[i2]! as string).trim() as T_trim}}}v.named=mzca_named.fn(v.named);v.ovr=mzca_override.fn(v.ovr);if(typeof v.uni==='string'){if(typeof v.uni==='string'){v.uni=(v.uni as string).toLowerCase() as T_lower}}v.map=mzca_map.fn(v.map)}return v}return mzca_root});
`
