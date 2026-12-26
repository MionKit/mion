package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func lowerString(id string) *reflection.RunType {
	return formattedString(id, "stringFormat", map[string]any{"transform": map[string]any{"lowercase": true}})
}

func indexSigOf(id string, key, value *reflection.RunType, flags ...string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindIndexSignature, Index: key, Child: value, Flags: flags}
}

// A record writes each value back under its key; declared keys are left to their own member.
func TestFormatTransform_RecordValues(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	lower := lowerString("lw")
	trim := formattedString("tr", "stringFormat", map[string]any{"transform": map[string]any{"trim": true}})
	readonlySig := indexSigOf("ix3", str, lower)
	readonlySig.Readonly = true
	expectTypedBodies(t, []typedBodyRow{
		{"record", objectOf("r1", indexSigOf("ix1", str, lower)), "formatTransform",
			"{for(const k0 in v){v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}return v}",
			"{for(const k0 in v){v[k0]=v[k0].toLowerCase()}return v}"},
		// A declared field of another type: the keyed write goes loose (mixed-index-signature-write).
		{"declared keys skipped", objectOf("r2", prop("", "a", false, trim), indexSigOf("ix2", str, lower)), "formatTransform",
			"(v:any):any{v.a=(v.a as string).trim() as T_tr;for(const k0 in v){if(siblingNamed_ix2.has(k0))continue;v[k0]! =(v[k0]! as string).toLowerCase() as T_lw}return v}",
			"{v.a=v.a.trim();for(const k0 in v){if(siblingNamed_ix2.has(k0))continue;v[k0]=v[k0].toLowerCase()}return v}"},
		{"readonly record", objectOf("r3", readonlySig), "formatTransform",
			"(v:any):any{for(const k0 in v){", "{for(const k0 in v){"},
		sameBody("pattern key then catch-all", objectOf("r4", indexSigOf("ix4", str, lower, patternKeyFlag+"^x"), indexSigOf("ix5", str, trim)),
			"formatTransform", "for(const k0 in v){if(re0.test(k0)){"),
		sameBody("number key", objectOf("r5", indexSigOf("ix6", num, lower)), "formatTransform",
			"for(const k0 in v){if(Number.isFinite(+k0)&&String(+k0)===k0){"),
		sameBody("signature with no parent", indexSigOf("ix7", str, lower), "formatTransform", "{for(const k0 in v){"),
	})
	if body := typedBody(objectOf("r6", indexSigOf("ix8", str, str)), "formatTransform", false).js; body != "function formatTransform(v){return v}" {
		t.Errorf("a record of plain strings must be the identity, got:\n%s", body)
	}
}

// A Map or Set is refilled in place from a snapshot, keys and items included.
func TestFormatTransform_MapAndSetRefillInPlace(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	lower := lowerString("lw")
	item := objectOf("o1", prop("", "a", false, lower))
	// ReadonlyMap and ReadonlySet are built as non-serializable classes, never as a Map or Set.
	readonlyMap := &reflection.RunType{ID: "rm", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable, TypeName: "ReadonlyMap"}
	expectTypedBodies(t, []typedBodyRow{
		{"Map values", collectionOf("m1", reflection.SubKindMap, str, lower), "formatTransform",
			"{const s0=Array.from(v);v.clear();for(const e0 of s0){e0[1]=(e0[1] as string).toLowerCase() as T_lw;v.set(e0[0],e0[1])}return v}",
			"{const s0=Array.from(v);v.clear();for(const e0 of s0){e0[1]=e0[1].toLowerCase();v.set(e0[0],e0[1])}return v}"},
		{"Map keys", collectionOf("m2", reflection.SubKindMap, lower, num), "formatTransform",
			"for(const e0 of s0){e0[0]=(e0[0] as string).toLowerCase() as T_lw;v.set(e0[0],e0[1])}",
			"for(const e0 of s0){e0[0]=e0[0].toLowerCase();v.set(e0[0],e0[1])}"},
		{"Set items", collectionOf("e1", reflection.SubKindSet, lower), "formatTransform",
			"{const s0=Array.from(v);v.clear();for(let e0 of s0){e0=(e0 as string).toLowerCase() as T_lw;v.add(e0)}return v}",
			"{const s0=Array.from(v);v.clear();for(let e0 of s0){e0=e0.toLowerCase();v.add(e0)}return v}"},
		{"Set of objects", collectionOf("e2", reflection.SubKindSet, item), "formatTransform",
			"for(let e0 of s0){e0.a=(e0.a as string).toLowerCase() as T_lw;v.add(e0)}",
			"for(let e0 of s0){e0.a=e0.a.toLowerCase();v.add(e0)}"},
		{"ReadonlyMap", readonlyMap, "formatTransform", "(v:T_rm):T_rm{return v}", "function formatTransform(v){return v}"},
		{"Map of plain values", collectionOf("m3", reflection.SubKindMap, str, num), "formatTransform", "(v:T_m3):T_m3{return v}",
			"function formatTransform(v){return v}"},
	})
}
