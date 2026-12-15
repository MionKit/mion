package main

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/tspath"
)

func extract(t *testing.T, src, name string) any {
	t.Helper()
	sf := parser.ParseSourceFile(
		ast.SourceFileParseOptions{FileName: "/case.ts", Path: tspath.Path("/case.ts")},
		src,
		core.ScriptKindTS,
	)
	init := findConstInitializer(sf, name)
	if init == nil {
		t.Fatalf("%s not found", name)
	}
	return walk(src, unwrapAsExpression(init))
}

func TestWalkReadsCaseInsideDefineCall(t *testing.T) {
	src := `export const CASES: Readonly<Record<string, Run>> = {
  wrapped: defineSerializationCase<number>({title: 'n', cloneEncoder: () => createJsonEncoderFn<number>()}),
  plain: {cloneEncoder: () => enc()},
  other: someCall({cloneEncoder: () => enc()}),
};`
	got, ok := extract(t, src, "CASES").(map[string]any)
	if !ok {
		t.Fatalf("expected a map, got %#v", got)
	}
	wrapped, _ := got["wrapped"].(map[string]any)
	if wrapped["cloneEncoder"] != "createJsonEncoderFn<number>()" {
		t.Errorf("wrapped case body = %#v", wrapped["cloneEncoder"])
	}
	plain, _ := got["plain"].(map[string]any)
	if plain["cloneEncoder"] != "enc()" {
		t.Errorf("plain case body = %#v", plain["cloneEncoder"])
	}
	if _, found := got["other"]; found {
		t.Errorf("a call that is not a define helper must be skipped, got %#v", got["other"])
	}
}
