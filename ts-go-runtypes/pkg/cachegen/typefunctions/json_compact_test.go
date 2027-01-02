package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// compactPinNodes: a named Map compiles as its own entry; an unnamed one inlines into the root.
func compactPinNodes(mapTypeName string) []*reflection.RunType {
	position0, position1 := 0, 1
	return []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("dat")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: mapTypeName, Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "nv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("map")},
		{ID: "nest", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{makeRef("mk"), makeRef("nv")}},
		{ID: "pM", Kind: reflection.KindPropertySignature, Name: "m", IsSafeName: true, Child: makeRef("map")},
		{ID: "pD", Kind: reflection.KindPropertySignature, Name: "d", IsSafeName: true, Child: makeRef("dat")},
		{ID: "pO", Kind: reflection.KindPropertySignature, Name: "o", IsSafeName: true, Optional: true, Child: makeRef("dat")},
		{ID: "pH", Kind: reflection.KindPropertySignature, Name: "h", IsSafeName: true, Optional: true, NonEnumerable: true, Child: makeRef("dat")},
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pM"), makeRef("pD")}},
		{ID: "slots", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pD"), makeRef("pO"), makeRef("pH")}},
	}
}

// The compact families glue each slot's node into the positional array or the rebuild: a slot read as text drops out.
func TestCompactJson_OutputPins(t *testing.T) {
	for _, pin := range []struct {
		family, mapTypeName, id, want string
	}{
		{"compactForJson", "Map", "root", "function root(v){return [v.d.toISOString(),map.fn(v.m)]}"},
		{"compactForJson", "", "root", "const ctxFn0=function(v){const a0=[];for(const e0 of v.m)" +
			"a0.push([e0[0],e0[1].toISOString()]);return a0};function root(v){return [v.d.toISOString(),ctxFn0(v)]}"},
		{"compactForJson", "", "nest", "const ctxFn0=function(e0){const a1=[];for(const e1 of e0[1])a1.push([e1[0],e1[1].toISOString()]);return a1};" +
			"function nest(v){const a0=[];for(const e0 of v)a0.push([e0[0],ctxFn0(e0)]);return a0}"},
		{"compactForJson", "", "slots", "function slots(v){return [v.d.toISOString()," +
			"!Object.prototype.propertyIsEnumerable.call(v,'h')||v.h===undefined?0:v.h.toISOString(),v.o===undefined?0:v.o.toISOString()]}"},
		{"compactFromJson", "Map", "root", "function root(v){if(Array.isArray(v)){let p0=v[1];try{p0=map.fn(p0)}" +
			"catch(de0){throw utl.atPath(de0,'$[1]')}let p1=v[0];p1=typeof p1==='string'?" + dateText("p1") + ":p1;" +
			"const r0={m:p0,d:p1};v=r0}return v}"},
		{"compactFromJson", "", "slots", "function slots(v){if(Array.isArray(v)){let p0=v[0];" +
			"p0=typeof p0==='string'?" + dateText("p0") + ":p0;const r0={d:p0};if(v[2]!==undefined&&v[2]!==0){" +
			"let p1=v[2];p1=typeof p1==='string'?" + dateText("p1") + ":p1;r0.o=p1}if(v[1]!==undefined&&v[1]!==0){" +
			"let p2=v[1];p2=typeof p2==='string'?" + dateText("p2") + ":p2;r0.h=p2}v=r0}return v}"},
	} {
		entry := familyEntry(t, compactPinNodes(pin.mapTypeName), pin.family, pin.id)
		entry = strings.ReplaceAll(entry, operations.PlainHash(pin.family)+"_", "")
		if !strings.Contains(entry, pin.want) {
			t.Errorf("%s %s (Map name %q):\nwant %s\nin   %s", pin.family, pin.id, pin.mapTypeName, pin.want, entry)
		}
	}
}

// Changing a row breaks stored compact JSON and every older peer.
func TestCompactPlaces(t *testing.T) {
	for _, row := range []struct{ name, want string }{
		{"b a", "a b"},
		{"z? b a? c", "b c a? z?"},
		{"10 2 1 01", "01 1 10 2"},
		{"a! é Z a \" a2 a10", "\" Z a a! a10 a2 é"},
		{"", ""},
	} {
		written := strings.Fields(row.name)
		// Every rotation is another written order of the same keys.
		for range max(len(written), 1) {
			keys, placed := make([]compactKey, len(written)), make([]string, len(written))
			for i, key := range written {
				name, optional := strings.CutSuffix(key, "?")
				keys[i] = compactKey{name, optional}
			}
			for i, place := range compactPlaces(keys) {
				placed[place] = written[i]
			}
			if got := strings.Join(placed, " "); got != row.want {
				t.Errorf("%v: places %q, want %q", written, got, row.want)
			}
			if len(written) > 0 {
				written = append(written[1:], written[0])
			}
		}
	}
}
