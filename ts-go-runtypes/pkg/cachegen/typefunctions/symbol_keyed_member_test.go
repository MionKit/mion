package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var symbolKeyedDropCodes = map[string]string{
	"validate":              diagnostics.CodeVLSymbolKeyedDropped,
	"validationErrors":      diagnostics.CodeVESymbolKeyedDropped,
	"prepareForJsonMutate":  diagnostics.CodePJSymbolKeyedDropped,
	"prepareForJsonClone":   diagnostics.CodePJSSymbolKeyedDropped,
	"restoreFromJsonMutate": diagnostics.CodeRJSymbolKeyedDropped,
	"restoreFromJsonClone":  diagnostics.CodeRJSymbolKeyedDropped,
}

// Every serde family drops a symbol-keyed property with its `-symbol-key-dropped` Warning, and nothing reads tsgo's `\xFE@tag` as a string key.
func TestSymbolKeyedProperty_DropsInEveryFamily(t *testing.T) {
	for _, fam := range allSerdeFamilies {
		value := &reflection.RunType{ID: "s", Kind: reflection.KindString}
		name := &reflection.RunType{ID: "pn", Kind: reflection.KindPropertySignature, Name: "name", Child: makeRef("s")}
		tag := &reflection.RunType{ID: "pt", Kind: reflection.KindPropertySignature, Name: "\xFE@tag", Child: makeRef("s")}
		obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pn"), makeRef("pt")}}
		dump := protocol.Dump{RunTypes: []*reflection.RunType{value, name, tag, obj}}
		out, sink := renderWithDiag(t, dump, fam, "obj")
		if strings.Contains(out, "\xFE") || strings.Contains(out, "@tag") {
			t.Errorf("[%s] the symbol key must not reach the generated code; got:\n%s", fam, out)
		}
		got, ok := findCode(sink, symbolKeyedDropCodes[fam])
		if !ok {
			t.Errorf("[%s] expected %s; sink=%+v", fam, symbolKeyedDropCodes[fam], sink)
			continue
		}
		if got.Severity != diagnostics.SeverityWarning {
			t.Errorf("[%s] %s severity = %v, want Warning", fam, got.Code, got.Severity)
		}
		if len(got.Args) == 0 || got.Args[0] != "[tag]" {
			t.Errorf("[%s] %s must name the key as written, got %v", fam, got.Code, got.Args)
		}
	}
}

// A strict check never counts the symbol key: `{name, [tag]}` has one string key.
func TestSymbolKeyedProperty_StrictCountsStringKeysOnly(t *testing.T) {
	value := &reflection.RunType{ID: "s", Kind: reflection.KindString}
	name := &reflection.RunType{ID: "pn", Kind: reflection.KindPropertySignature, Name: "name", Child: makeRef("s")}
	tag := &reflection.RunType{ID: "pt", Kind: reflection.KindPropertySignature, Name: "\xFE@tag", Child: makeRef("s")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pn"), makeRef("pt")}}
	out := renderModule(t, protocol.Dump{RunTypes: []*reflection.RunType{value, name, tag, obj}}, "validateStrict")
	if strings.Contains(out, "\xFE") || strings.Contains(out, "@tag") || !strings.Contains(out, "cntEK(v) === 1") {
		t.Errorf("the strict check must count one key and never name the symbol key; got:\n%s", out)
	}
}

// A union arm's symbol key is dropped with the `-symbol-key-dropped` Warning, never merged in as the string key `\xFE@tag`.
func TestSymbolKeyedProperty_UnionArmDropped(t *testing.T) {
	for _, fam := range []string{"validate", "prepareForJsonMutate", "prepareForJsonClone", "restoreFromJsonMutate", "restoreFromJsonClone"} {
		date := mkDate()
		value := &reflection.RunType{ID: "s", Kind: reflection.KindString}
		name := &reflection.RunType{ID: "pn", Kind: reflection.KindPropertySignature, Name: "name", Child: makeRef("s")}
		tag := &reflection.RunType{ID: "pt", Kind: reflection.KindPropertySignature, Name: "\xFE@tag", Child: makeRef("s")}
		obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pn"), makeRef("pt")}}
		union := &reflection.RunType{
			ID: "uni", Kind: reflection.KindUnion,
			Children:          []*reflection.RunType{makeRef("dat"), makeRef("obj")},
			SafeUnionChildren: []*reflection.RunType{makeRef("dat"), makeRef("obj")},
		}
		dump := protocol.Dump{RunTypes: []*reflection.RunType{date, value, name, tag, obj, union}}
		out, sink := renderWithDiag(t, dump, fam, "uni")
		if strings.Contains(out, "\xFE") || strings.Contains(out, "@tag") {
			t.Errorf("[%s] the symbol key must not reach the union code; got:\n%s", fam, out)
		}
		if _, ok := findCode(sink, symbolKeyedDropCodes[fam]); !ok {
			t.Errorf("[%s] expected %s; sink=%+v", fam, symbolKeyedDropCodes[fam], sink)
		}
	}
}

// JSON.stringify never writes a symbol key, so the mutate encoder never `delete`s one, even holding a Promise.
func TestSymbolKeyedProperty_MutateNeverDeletesIt(t *testing.T) {
	value := &reflection.RunType{ID: "s", Kind: reflection.KindString}
	promise := &reflection.RunType{ID: "prm", Kind: reflection.KindPromise}
	name := &reflection.RunType{ID: "pn", Kind: reflection.KindPropertySignature, Name: "name", Child: makeRef("s")}
	tag := &reflection.RunType{ID: "pt", Kind: reflection.KindPropertySignature, Name: "\xFE@tag", Child: makeRef("prm")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pn"), makeRef("pt")}}
	out := renderModule(t, protocol.Dump{RunTypes: []*reflection.RunType{value, promise, name, tag, obj}}, "prepareForJsonMutate")
	if strings.Contains(out, "delete") || strings.Contains(out, "@tag") {
		t.Errorf("the mutate encoder must not delete a symbol key; got:\n%s", out)
	}
}

// A symbol-keyed method is named `[tag]` in its `-method-dropped` message, never with tsgo's internal `\xFE@` spelling.
func TestSymbolKeyedMethod_LabelIsReadable(t *testing.T) {
	methodDropCodes := map[string]string{
		"validate":              diagnostics.CodeVLMethodDropped,
		"validationErrors":      diagnostics.CodeVEMethodDropped,
		"prepareForJsonMutate":  diagnostics.CodePJMethodDropped,
		"prepareForJsonClone":   diagnostics.CodePJSMethodDropped,
		"restoreFromJsonMutate": diagnostics.CodeRJMethodDropped,
	}
	for fam, code := range methodDropCodes {
		value := &reflection.RunType{ID: "s", Kind: reflection.KindString}
		name := &reflection.RunType{ID: "pn", Kind: reflection.KindPropertySignature, Name: "name", Child: makeRef("s")}
		method := &reflection.RunType{ID: "mt", Kind: reflection.KindMethodSignature, Name: "\xFE@tag"}
		obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pn"), makeRef("mt")}}
		dump := protocol.Dump{RunTypes: []*reflection.RunType{value, name, method, obj}}
		_, sink := renderWithDiag(t, dump, fam, "obj")
		got, ok := findCode(sink, code)
		if !ok {
			t.Errorf("[%s] expected %s; sink=%+v", fam, code, sink)
			continue
		}
		if len(got.Args) == 0 || got.Args[0] != "[tag]" {
			t.Errorf("[%s] %s must name the method `[tag]`, got %q", fam, code, got.Args)
		}
	}
}
