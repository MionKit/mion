package typefunctions

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestValidationErrors_WholeBody pins the whole validation errors body of one value that reaches every arm gluing a
// child: Map, Set, a tuple with optional and rest members, index signatures with and without a catch-all,
// patternProperties, propertyNames, contains and a format check below the root.
func TestValidationErrors_WholeBody(t *testing.T) {
	position1, position2 := 1, 2
	refTable := map[string]*reflection.RunType{}
	for _, node := range deepValidateDump().RunTypes {
		refTable[node.ID] = node
	}
	for _, node := range []*reflection.RunType{
		{ID: "tmOpt", Kind: reflection.KindTupleMember, Position: &position1, Optional: true, Child: makeRef("num")},
		{ID: "tmRest2", Kind: reflection.KindTupleMember, Position: &position2, Flags: []string{"rest"}, Child: makeRef("short")},
		{ID: "tup2", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tmOpt"), makeRef("tmRest2")}},
		{ID: "idxNum", Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("inner")},
		{ID: "keyTpl", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
			"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindNumber)}}}}},
		{ID: "idxTpl", Kind: reflection.KindIndexSignature, Index: makeRef("keyTpl"), Child: makeRef("num")},
		{ID: "rec2", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idxNum"), makeRef("idxTpl")}},
		{ID: "rec3", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idxNum")}},
		{ID: "pTup2", Kind: reflection.KindPropertySignature, Name: "tup2", IsSafeName: true, Child: makeRef("tup2")},
		{ID: "pRec2", Kind: reflection.KindPropertySignature, Name: "rec2", IsSafeName: true, Child: makeRef("rec2")},
		{ID: "pRec3", Kind: reflection.KindPropertySignature, Name: "rec3", IsSafeName: true, Child: makeRef("rec3")},
	} {
		refTable[node.ID] = node
	}
	root := &reflection.RunType{ID: "body", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pMap"),
		makeRef("pSet"), makeRef("pTup2"), makeRef("pRec"), makeRef("pRec2"), makeRef("pRec3"),
		makeRef("pArr")}}
	walker := NewWalker(root, "verr_body", FamilyByKey("validationErrors").Emitter)
	walker.RefTable = refTable
	walker.inlineCtx.InlineAllInternal = true
	compiled := compileText(walker)
	if compiled.unsupported {
		t.Fatal("unexpected unsupported")
	}
	want, err := os.ReadFile(filepath.Join("testdata", "validation_errors_body.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if compiled.inner.js != string(want) {
		t.Errorf("validation errors body changed:\n%s", compiled.inner)
	}
}
