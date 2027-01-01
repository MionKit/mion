package typefunctions

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// keyedRecordText is every line one family writes for `Record<key, Date>`.
func keyedRecordText(family FamilySpec, key *reflection.RunType) string {
	key.ID = "key"
	types := map[string]*reflection.RunType{
		"key": key,
		"dat": {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		"idx": {ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("key"), Child: makeRef("dat")},
		"obj": {ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")}},
	}
	walker := NewWalker(types["obj"], "pin", family.Emitter)
	walker.RefTable = types
	return compileText(walker).all().js
}

func TestIndexKeyFormat_WritesCodeOnlyWhereTheAnswerCounts(t *testing.T) {
	key := func(annotation *reflection.FormatAnnotation) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindString, FormatAnnotation: annotation}
	}
	// One signature: these do the same for a good and a wrong key.
	unchanged := []string{"classSerializerReg", "compactForJson", "compactFromJson", "formatTransform",
		"prepareForJsonClone", "prepareForJsonMutate", "restoreFromJsonClone", "restoreFromJsonMutate"}
	for _, family := range Families {
		plain := keyedRecordText(family, key(nil))
		if got := keyedRecordText(family, key(&reflection.FormatAnnotation{Name: "myKey"})); got != plain {
			t.Errorf("%s, a format mion does not know:\n got %s\nwant %s", family.Key, got, plain)
		}
		short := keyedRecordText(family, key(&reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 3.0}}))
		// Its key is read by number, which every check of the printed accessors must know.
		number := key(&reflection.FormatAnnotation{Name: "numberFormat", Params: map[string]any{"max": 9.0}})
		number.Kind = reflection.KindNumber
		keyedRecordText(family, number)
		if isChanged := short != plain; isChanged == slices.Contains(unchanged, family.Key) {
			t.Errorf("%s, a lone formatted key, changed: %v\n got %s", family.Key, isChanged, short)
		}
	}
}
