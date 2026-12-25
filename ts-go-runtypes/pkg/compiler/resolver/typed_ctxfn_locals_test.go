package resolver_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
)

// ctxFnLocalTypes declares types whose hoisted context fns take a walker local as a param.
const ctxFnLocalTypes = `import {createJsonDecoderFn, createJsonParseFn, createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
interface Item { id: number; at: Date }
interface A { kind: 'a'; at: Date; m: Map<string, {x: bigint}> }
interface B { kind: 'b'; n: number; s: Set<{d: Date}> }
export type Pairs = Map<string, Item>;
export type Keyed = Map<Item, Item>;
export type Shape = A | B | number;
class CtxFnPoint { x = 1 }
// A named class may write any JSON kind, so it and the object member A are each a pair.
export type Tagged = A | number | CtxFnPoint;
export type Big = Map<string, bigint[]>;
export type Keys = Map<string[], number>;
export type Row = [string, ...Item[]];
`

const ctxFnLocalCallsStatic = `export const decodePairs = createJsonDecoderFn<Pairs>();
export const parsePairs = createJsonParseFn<Pairs>();
export const parseKeyed = createJsonParseFn<Keyed>();
export const parseShape = createJsonParseFn<Shape>();
export const parseTagged = createJsonParseFn<Tagged>();
export const isBig = createValidateFn<Big>(undefined, {typedInput: true});
export const bigErrors = createGetValidationErrorsFn<Big>(undefined, {typedInput: true});
export const isKeys = createValidateFn<Keys>(undefined, {typedInput: true});
export const keysErrors = createGetValidationErrorsFn<Keys>(undefined, {typedInput: true});
export const isRow = createValidateFn<Row>(undefined, {typedInput: true});
export const rowErrors = createGetValidationErrorsFn<Row>(undefined, {typedInput: true});
`

const ctxFnLocalCallsReflection = `const item: Item = {id: 1, at: new Date(0)};
const pairs: Pairs = new Map([['a', item]]);
const keyed: Keyed = new Map([[item, item]]);
const shape = 1 as Shape;
const tagged = 1 as Tagged;
const big: Big = new Map([['a', [1n]]]);
const row: Row = ['a', item];
const keys: Keys = new Map([[['a'], 1]]);
export const decodePairs = createJsonDecoderFn(pairs);
export const parsePairs = createJsonParseFn(pairs);
export const parseKeyed = createJsonParseFn(keyed);
export const parseShape = createJsonParseFn(shape);
export const parseTagged = createJsonParseFn(tagged);
export const isBig = createValidateFn(big, {typedInput: true});
export const bigErrors = createGetValidationErrorsFn(big, {typedInput: true});
export const isKeys = createValidateFn(keys, {typedInput: true});
export const keysErrors = createGetValidationErrorsFn(keys, {typedInput: true});
export const isRow = createValidateFn(row, {typedInput: true});
export const rowErrors = createGetValidationErrorsFn(row, {typedInput: true});
`

// ctxFnReads is what the context fns of some modules take, and each call's first argument, type ids cut.
type ctxFnReads struct {
	params, items map[string]bool
	untyped       []string
}

func readCtxFns(modules map[string]string) ctxFnReads {
	reads := ctxFnReads{params: map[string]bool{}, items: map[string]bool{}}
	for _, text := range modules {
		sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/entry.ts", Path: tspath.Path("/entry.ts")}, text, core.ScriptKindTS)
		var visit ast.Visitor
		visit = func(node *ast.Node) bool {
			if ast.IsVariableDeclaration(node) && strings.HasPrefix(node.Name().Text(), "ctxFn") {
				for _, param := range node.Initializer().Parameters() {
					local := param.Name().Text()
					if param.Type() == nil || param.Type().Kind == ast.KindAnyKeyword {
						reads.untyped = append(reads.untyped, node.Name().Text()+" "+local)
						continue
					}
					reads.params[local+": "+withoutTypeIDs(text, param.Type())] = true
				}
			}
			if ast.IsCallExpression(node) && len(node.Arguments()) > 0 {
				reads.items[withoutTypeIDs(text, node.Arguments()[0])] = true
			}
			return node.ForEachChild(visit)
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
	return reads
}

// withoutTypeIDs is node's text with each `T_id` and `W_id` cut to its prefix.
func withoutTypeIDs(text string, node *ast.Node) string {
	var out strings.Builder
	at := scanner.SkipTrivia(text, node.Pos())
	var visit ast.Visitor
	visit = func(child *ast.Node) bool {
		if ast.IsIdentifier(child) && (strings.HasPrefix(child.Text(), "T_") || strings.HasPrefix(child.Text(), "W_")) {
			start := scanner.SkipTrivia(text, child.Pos())
			out.WriteString(text[at : start+len("T_")])
			at = child.End()
		}
		return child.ForEachChild(visit)
	}
	visit(node)
	out.WriteString(text[at:node.End()])
	return out.String()
}

// assertCtxFnLocalsTyped checks every local is typed, so no typed fn lands on scriptc's dynamic tier.
func assertCtxFnLocalsTyped(t *testing.T, calls string) {
	t.Helper()
	reads := readCtxFns(scriptcEntryModules(t, ctxFnLocalTypes+calls))
	if len(reads.untyped) > 0 {
		t.Errorf("typed context fns take untyped locals: %v", reads.untyped)
	}
	for _, want := range []string{
		"me0: W_[number]", "obj0: Extract<W_, [-1, object]>[1]", "val0: T_", "k0: T_",
	} {
		if !reads.params[want] {
			t.Errorf("no context fn takes %s, got %v", want, slices.Sorted(maps.Keys(reads.params)))
		}
	}
	for _, want := range []string{"(v[i0] as T_)", "me0[0]", "me0[1]"} {
		if reads.items[want] {
			continue
		}
		t.Errorf("no call passes %s, got %v", want, slices.Sorted(maps.Keys(reads.items)))
	}
}

func TestTypedCtxFnLocals_StaticForm(t *testing.T) {
	assertCtxFnLocalsTyped(t, ctxFnLocalCallsStatic)
}

func TestTypedCtxFnLocals_ReflectionForm(t *testing.T) {
	assertCtxFnLocalsTyped(t, ctxFnLocalCallsReflection)
}
