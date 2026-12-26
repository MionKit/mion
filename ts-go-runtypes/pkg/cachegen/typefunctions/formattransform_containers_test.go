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
