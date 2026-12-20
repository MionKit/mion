package tsannotate

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
)

func TestFunction(t *testing.T) {
	cases := []struct{ name, code, want string }{
		{"unused params gain _, untyped ones any",
			"function g(utl: RTUtils){function f(v, pth){return v}return f}",
			"function g(_utl: RTUtils){function f(v?: any, _pth?: any){return v}return f}"},
		// Found by the typed-emit fuzz lane: a `never` validator never reads v, and its `v is T` follows the rename.
		{"a type predicate follows its parameter's rename",
			"function g(utl: RTUtils){function f(v: any): v is never{return false}return f}",
			"function g(_utl: RTUtils){function f(_v: any): _v is never{return false}return f}"},
		{"accumulators and catch bindings",
			"function g(utl){const r = {a: 1}; let x; try {} catch (e) {} return [r, x, utl]}",
			"function g(utl?: any){const r: any = {a: 1}; let x: any; try {} catch (e: any) {} return [r, x, utl]}"},
		// Found by the typed-emit fuzz lane: a Set<never> check loops without reading the item.
		{"an unread loop variable gains _",
			"function f(v: any, _w){for (const item0 of v.values()) {return false}for (const _k in v) {return 1}return true}",
			"function f(v: any, _w?: any){for (const _item0 of v.values()) {return false}for (const _k in v) {return 1}return true}"},
		// Found by review: a parameter only another parameter's default reads is still used.
		{"a parameter read by a later default keeps its name",
			"function(utl){return (a, b = a) => b}",
			"function(_utl?: any){return (a?: any, b: any = a) => b}"},
		// Found by the scriptc suites lane: scriptc calls no method and reads no `length` on an `any` value.
		{"an empty array is any[]",
			"function f(o){const keys = []; for (const k in o) keys.push(k); return keys}",
			"function f(o?: any){const keys: any[] = []; for (const k in o) keys.push(k); return keys}"},
		{"already-typed wire object local stays untouched",
			"function f(v: any){const _r: W_abc = {a: v.a}; return _r}",
			"function f(v: any){const _r: W_abc = {a: v.a}; return _r}"},
		{"recursive arrow gains : any return type",
			"function(){const canonical = (value) => Array.isArray(value) ? canonical(value[0]) : ''; return canonical}",
			"function(){const canonical = (value?: any): any => Array.isArray(value) ? canonical(value[0]) : ''; return canonical}"},
		{"bare-parameter recursive arrow closes parens before : any",
			"function(){const f = x => f(x); return f}",
			"function(){const f = (x?: any): any => f(x); return f}"},
		{"recursive function expression gains : any return type",
			"function(){const walk = function(v){ return v ? walk(v.next) : null }; return walk}",
			"function(){const walk = function(v?: any): any{ return v ? walk(v.next) : null }; return walk}"},
		{"unparsable input comes back unchanged", "function (", "function ("},
	}
	for _, c := range cases {
		if got := Function(c.code); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// A bare parameter is told by its position, never by text: a `(` in a comment does not count.
func TestFunction_BareArrowParameter(t *testing.T) {
	cases := []struct{ code, want string }{
		{"x => x", "(x?: any) => x"},
		{"async x => x", "async (x?: any) => x"},
		{"(x) => x", "(x?: any) => x"},
		{"async (x) => x", "async (x?: any) => x"},
		{"( /*c*/ x /*)*/ ) => x", "( /*c*/ x?: any /*)*/ ) => x"},
		{"/*c*/ x => x", "/*c*/ (x?: any) => x"},
		{"async/*c*/x=>x", "async/*c*/(x?: any)=>x"},
		{"/*(*/ async x => x", "/*(*/ async (x?: any) => x"},
	}
	for _, testCase := range cases {
		if got, want := Function("function(){return "+testCase.code+"}"), "function(){return "+testCase.want+"}"; got != want {
			t.Errorf("%s:\n got %s\nwant %s", testCase.code, got, want)
		}
	}
}

// An emitted catch body narrows its binding (`e instanceof TypeError`), so scriptc keeps it on the static tier.
func TestEmittedFunction_CatchBindingStaysUnknown(t *testing.T) {
	code := "function g(utl){let x; try {} catch (e) {if (!(e instanceof TypeError)) throw e;} return [x, utl]}"
	want := "function g(utl?: any){let x: any; try {} catch (e) {if (!(e instanceof TypeError)) throw e;} return [x, utl]}"
	if got := EmittedFunction(code); got != want {
		t.Errorf("EmittedFunction:\n got %s\nwant %s", got, want)
	}
}

func TestTypeofOnlyNames(t *testing.T) {
	got := TypeofOnlyNames("function(){if (typeof Bun !== 'undefined' && typeof Deno === 'object') return Deno.version}")
	if len(got) != 1 || got[0] != "Bun" {
		t.Errorf("TypeofOnlyNames = %v, want [Bun]", got)
	}
}

// bindingKinds says, for every declaration kind a generated function can hold, what annotate does with it: an arm, or
// nothing because the binding is already typed or shares an annotated parent's type.
var bindingKinds = map[ast.Kind]string{
	ast.KindParameter:                   "arm: typed any, `_` when unread",
	ast.KindVariableDeclaration:         "arm: typed any when TS would infer too narrowly, `_` when an unread loop variable",
	ast.KindBindingElement:              "none: shares its pattern's annotation",
	ast.KindFunctionDeclaration:         "none: its parameters carry the types",
	ast.KindFunctionExpression:          "arm: : any return type when recursive",
	ast.KindArrowFunction:               "arm: : any return type when recursive",
	ast.KindClassDeclaration:            "none: its members carry the types",
	ast.KindClassExpression:             "none: its members carry the types",
	ast.KindMethodDeclaration:           "none: its parameters carry the types",
	ast.KindConstructor:                 "none: its parameters carry the types",
	ast.KindGetAccessor:                 "none: its parameters carry the types",
	ast.KindSetAccessor:                 "none: its parameter is typed any",
	ast.KindPropertyDeclaration:         "none: initialised from typed code",
	ast.KindPropertyAssignment:          "none: part of an annotated literal",
	ast.KindShorthandPropertyAssignment: "none: part of an annotated literal",
	ast.KindLabeledStatement:            "none: a label is no binding",
	ast.KindObjectLiteralExpression:     "none: typed at the variable it initialises",
	ast.KindBinaryExpression:            "none: a `this.x = …` assignment binds nothing new",
}

// bindingKindsSample writes every kind bindingKinds names, untyped, the way generated and pure-fn code does.
const bindingKindsSample = `function(utl, {a, b: [c]}, ...rest){
  let x; const o = {p: 1, q() {}, a}; const arr = [];
  try {} catch (e) {}
  for (const item of rest) {}
  function inner(y) { return y }
  const f = function(z) { return z ? f : z }, g = (w) => w ? g : w;
  class K { m = 1; constructor(v) { this.v = v } get n() { return 1 } set n(s) {} method(t) { return t } }
  const C = class {};
  outer: for (const k in o) { break outer }
  return [x, o, arr, inner, f, g, K, C, a, c, utl]
}`

// TestAnnotate_EveryBindingKindHasARow: every declaration in the sample has a row, every row's kind appears, and only an
// arm row produces an insertion.
func TestAnnotate_EveryBindingKindHasARow(t *testing.T) {
	sourceFile, wrapped := parseWrapped(bindingKindsSample)
	if sourceFile == nil {
		t.Fatal("sample does not parse")
	}
	seen := map[ast.Kind]bool{}
	armed := map[ast.Kind]bool{}
	var walk ast.Visitor
	walk = func(node *ast.Node) bool {
		if ast.IsDeclarationNode(node) || node.Kind == ast.KindLabeledStatement {
			row, ok := bindingKinds[node.Kind]
			if !ok {
				t.Errorf("declaration kind %v has no row in bindingKinds", node.Kind)
			}
			seen[node.Kind] = true
			if len(annotate(wrapped, node, annotateUntyped)) > 0 {
				armed[node.Kind] = true
				if row[:4] != "arm:" {
					t.Errorf("kind %v: annotate inserts, its row says %q", node.Kind, row)
				}
			}
		}
		node.ForEachChild(walk)
		return false
	}
	sourceFile.AsNode().ForEachChild(walk)
	for kind, row := range bindingKinds {
		if !seen[kind] {
			t.Errorf("kind %v has a row but bindingKindsSample never writes one", kind)
		}
		if row[:4] == "arm:" && !armed[kind] {
			t.Errorf("kind %v: its row says arm, annotate never inserts", kind)
		}
	}
}

// TypedFunction trusts the author's types: only the unused-name `_` prefixes go in.
func TestTypedFunction_OnlyPrefixesUnusedNames(t *testing.T) {
	code := "function(utl: RTUtils, extra){const list = []; let last; for (const k in {a: 1}) last = 1; return list.map((x) => x + last);}"
	want := "function(_utl: RTUtils, _extra){const list = []; let last; for (const _k in {a: 1}) last = 1; return list.map((x) => x + last);}"
	if got := TypedFunction(code); got != want {
		t.Errorf("TypedFunction\n got %s\nwant %s", got, want)
	}
}
