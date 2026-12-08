package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// splitIndexSigObject builds `{[k: string]: S; [k: number]: N}`, as the resolver splits `Record<string | number, T>`.
func splitIndexSigObject(numberValue string) []*reflection.RunType {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	strKey := &reflection.RunType{ID: "sk", Kind: reflection.KindString}
	numKey := &reflection.RunType{ID: "nk", Kind: reflection.KindNumber}
	strSig := &reflection.RunType{ID: "sSig", Kind: reflection.KindIndexSignature, Index: makeRef("sk"), Child: makeRef("str")}
	numSig := &reflection.RunType{ID: "nSig", Kind: reflection.KindIndexSignature, Index: makeRef("nk"), Child: makeRef(numberValue)}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("sSig"), makeRef("nSig")}}
	return []*reflection.RunType{str, big, strKey, numKey, strSig, numSig, obj}
}

// count counts `needle` in the object entry's code string (the init line carries the code twice).
func count(t *testing.T, runTypes []*reflection.RunType, family, needle string) (int, string) {
	entry := familyEntry(t, runTypes, family, "obj")
	code, _, _ := strings.Cut(entry, ",function g_")
	return strings.Count(code, needle), entry
}

// A second signature with the same value type swept every key again: values written, checked and reported twice.
func TestRepeatedIndexSignatureSweepsOnce(t *testing.T) {
	runTypes := splitIndexSigObject("str")
	for _, fam := range []string{"prepareForJsonClone", "compactForJson"} {
		if got, out := count(t, runTypes, fam, "_r[k0] = "); got != 1 {
			t.Errorf("[%s] want one write per key, got %d:\n%s", fam, got, out)
		}
	}
	for _, fam := range []string{"validate", "validationErrors"} {
		if got, out := count(t, runTypes, fam, "for (const "); got != 1 {
			t.Errorf("[%s] want one for-in sweep, got %d:\n%s", fam, got, out)
		}
	}
}

func TestIndexSignaturesWithDifferentValuesBothSweep(t *testing.T) {
	runTypes := splitIndexSigObject("big")
	for _, fam := range []string{"validate", "validationErrors", "prepareForJsonMutate", "restoreFromJsonMutate", "prepareForJsonClone", "restoreFromJsonClone", "compactForJson", "compactFromJson", "removeUnknownKeys", "parseClone", "parseMutate", "parseCompact"} {
		if got, out := count(t, runTypes, fam, "for (const "); got != 1 {
			t.Errorf("[%s] want one narrowest-first for-in loop, got %d:\n%s", fam, got, out)
		}
		out := familyEntry(t, runTypes, fam, "obj")
		if !strings.Contains(out, "Number.isFinite(+k0) && String(+k0) === k0") {
			t.Errorf("[%s] must guard the narrower number signature:\n%s", fam, out)
		}
	}
	for _, fam := range []string{"prepareForJsonClone", "prepareForJsonMutate", "compactForJson"} {
		out := familyEntry(t, runTypes, fam, "obj")
		if !strings.Contains(out, ".toString()") {
			t.Errorf("[%s] must keep the bigint signature's transform:\n%s", fam, out)
		}
	}
}

// overlappingPatternObject builds `{[k: string]: string | bigint; [k: \`n${number}\`]: bigint}`.
func overlappingPatternObject() []*reflection.RunType {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	strOrBig := &reflection.RunType{ID: "sb", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("big")}}
	strKey := &reflection.RunType{ID: "sk", Kind: reflection.KindString}
	strSig := &reflection.RunType{ID: "sSig", Kind: reflection.KindIndexSignature, Index: makeRef("sk"), Child: makeRef("sb")}
	tplKey := &reflection.RunType{
		ID:   "tplKey",
		Kind: reflection.KindTemplateLiteral,
		Literal: map[string]any{
			"templateLiteral": map[string]any{
				"texts":        []any{"n", ""},
				"placeholders": []any{map[string]any{"kind": int(reflection.KindNumber)}},
			},
		},
	}
	patSig := &reflection.RunType{ID: "pSig", Kind: reflection.KindIndexSignature, Index: makeRef("tplKey"), Child: makeRef("big")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("sSig"), makeRef("pSig")}}
	return []*reflection.RunType{str, big, strOrBig, strKey, strSig, tplKey, patSig, obj}
}

func TestOverlappingPatternAndStringIndexSignatures(t *testing.T) {
	runTypes := overlappingPatternObject()
	for _, fam := range []string{"validate", "validationErrors", "prepareForJsonMutate", "restoreFromJsonMutate", "prepareForJsonClone", "restoreFromJsonClone", "compactForJson", "compactFromJson", "removeUnknownKeys", "parseClone", "parseMutate", "parseCompact"} {
		if got, out := count(t, runTypes, fam, "for (const "); got != 1 {
			t.Errorf("[%s] want one narrowest-first for-in loop, got %d:\n%s", fam, got, out)
		}
		out := familyEntry(t, runTypes, fam, "obj")
		if !strings.Contains(out, "reIdx0.test(k0)") {
			t.Errorf("[%s] must guard the narrower pattern signature:\n%s", fam, out)
		}
	}
}
