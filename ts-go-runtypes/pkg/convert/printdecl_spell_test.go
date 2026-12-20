package convert_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const spellSource = `export declare class Money { amount: number; owner: Owner }
export declare class Owner { name: string }
export declare class Zeta { z: number }
export declare class Alpha { a: number }
export declare enum Role { Admin = 'admin', User = 'user' }
declare const brand: unique symbol;
export type Tree = {value: number; kids: Tree[]} | string;
export type Holder = {role: Role; money: Money};
export type DirectMoney = Money;
export type DirectRole = Role;
export type DirectTree = Tree;
export type Forest = {trees: Tree[]};
export type Pair = Zeta | Alpha;
export type Weak = WeakMap<object, number>;
export type UserId = string & {[brand]: 'UserId'};
`

// spellNodes serializes every type alias of source by name, with a fresh printer over them.
func spellNodes(t *testing.T, source string) (*convert.DeclPrinter, map[string]*reflection.RunType) {
	t.Helper()
	prog, session, cwd := setupConvert(t, map[string]string{"main.ts": source})
	t.Cleanup(session.Close)
	typeChecker := session.Checker()
	nodes := map[string]*reflection.RunType{}
	for _, statement := range prog.SourceFile(tspath.ResolvePath(cwd, "main.ts")).Statements.Nodes {
		if statement.Kind == ast.KindTypeAliasDeclaration {
			symbol := typeChecker.GetSymbolAtLocation(statement.Name())
			nodes[statement.Name().Text()] = session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(typeChecker, symbol))
		}
	}
	return convert.NewDeclPrinter(session.Cache().NodeByID), nodes
}

func mustPrint(t *testing.T, printer *convert.DeclPrinter, node *reflection.RunType, spell convert.Spell) convert.Printed {
	t.Helper()
	printed, err := printer.Print(node, spell)
	if err != nil {
		t.Fatal(err)
	}
	return printed
}

// keyOf is the key of the declaration printer collected under name.
func keyOf(t *testing.T, printer *convert.DeclPrinter, name string) string {
	t.Helper()
	for _, decl := range printer.Decls() {
		if decl.Name == name {
			return decl.Key
		}
	}
	t.Fatalf("no declaration named %s", name)
	return ""
}

// TestDeclPrinter_APrintNamesItsDirectDeclarationsOnly: Owner, named by Money's body, stays with Money.
func TestDeclPrinter_APrintNamesItsDirectDeclarationsOnly(t *testing.T) {
	printer, nodes := spellNodes(t, spellSource)
	printed := mustPrint(t, printer, nodes["Holder"], nil)
	money, role, owner := keyOf(t, printer, "Money"), keyOf(t, printer, "Role"), keyOf(t, printer, "Owner")
	if !slices.Equal(printed.Refs, []string{money, role}) || printed.Exact != "" {
		t.Errorf("Holder %q names %v exactly %q, want [%s %s] and none", printed.Text, printed.Refs, printed.Exact, money, role)
	}
	if decl := printer.Decl(money); !slices.Equal(decl.Refs, []string{owner}) {
		t.Errorf("Money's body names %v, want [%s]", decl.Refs, owner)
	}
}

// TestDeclPrinter_APrintNamesItsDeclarationsInFirstUse: not in key order, which these keys do not follow.
func TestDeclPrinter_APrintNamesItsDeclarationsInFirstUse(t *testing.T) {
	printer, nodes := spellNodes(t, `export declare class Kiwi { k: number }
export declare class Lime { l: number }
export declare class Mango { m: number }
export declare class Nut { n: number }
export declare class Fig { f: number }
export type Fruit = Kiwi | Lime | Mango | Nut | Fig;
`)
	printed := mustPrint(t, printer, nodes["Fruit"], nil)
	var want []string
	for _, name := range []string{"Fig", "Kiwi", "Lime", "Mango", "Nut"} {
		want = append(want, keyOf(t, printer, name))
	}
	if !slices.Equal(printed.Refs, want) || slices.IsSorted(want) {
		t.Errorf("Fruit %q names %v, want %v, not in key order", printed.Text, printed.Refs, want)
	}
}

// TestDeclPrinter_AUseIsExactlyOneDeclarationOnlyWhenNothingIsAround: a class, an enum and a recursive alias used directly.
func TestDeclPrinter_AUseIsExactlyOneDeclarationOnlyWhenNothingIsAround(t *testing.T) {
	printer, nodes := spellNodes(t, spellSource)
	for name, declName := range map[string]string{"DirectMoney": "Money", "DirectRole": "Role", "DirectTree": "Tree"} {
		if printed := mustPrint(t, printer, nodes[name], nil); printed.Exact == "" || printed.Exact != keyOf(t, printer, declName) {
			t.Errorf("%s %q is exactly %q, want %s's key", name, printed.Text, printed.Exact, declName)
		}
	}
	for _, name := range []string{"Holder", "Weak", "UserId", "Pair"} {
		if printed := mustPrint(t, printer, nodes[name], nil); printed.Exact != "" || len(printed.Refs) == 0 {
			t.Errorf("%s %q is exactly %q naming %v, want more than one name", name, printed.Text, printed.Exact, printed.Refs)
		}
	}
}

// TestDeclPrinter_ASpelledPrintWritesTheSpellingAndCollectsNothing: union arms sort by the spelled name.
func TestDeclPrinter_ASpelledPrintWritesTheSpellingAndCollectsNothing(t *testing.T) {
	printer, nodes := spellNodes(t, spellSource)
	if printed := mustPrint(t, printer, nodes["Pair"], nil); printed.Text != "Alpha | Zeta" {
		t.Errorf("Pair prints %q", printed.Text)
	}
	count := len(printer.Decls())
	zeta, alpha := keyOf(t, printer, "Zeta"), keyOf(t, printer, "Alpha")
	spelled := map[string]string{zeta: "Aaa", alpha: "Zzz"}
	if printed := mustPrint(t, printer, nodes["Pair"], func(key string) string { return spelled[key] }); printed.Text != "Aaa | Zzz" {
		t.Errorf("spelled Pair prints %q, want Aaa | Zzz", printed.Text)
	}
	if len(printer.Decls()) != count {
		t.Errorf("a spelled print collected a declaration")
	}
	if _, err := printer.Print(nodes["Holder"], func(key string) string { return "X" }); err == nil || !strings.Contains(err.Error(), "did not collect") {
		t.Errorf("a spelled print reaching an uncollected declaration must refuse, got %v", err)
	}
}

// TestDeclPrinter_ASpelledPrintReachingAnUncollectedSymbolRefuses: a symbol key is collected on the first print too.
func TestDeclPrinter_ASpelledPrintReachingAnUncollectedSymbolRefuses(t *testing.T) {
	printer, nodes := spellNodes(t, spellSource)
	if _, err := printer.Print(nodes["UserId"], func(string) string { return "X" }); err == nil || !strings.Contains(err.Error(), "s:brand") {
		t.Errorf("a spelled print reaching an uncollected symbol must refuse, got %v", err)
	}
	if len(printer.Decls()) != 0 {
		t.Errorf("a spelled print collected %d declarations", len(printer.Decls()))
	}
}

// TestDeclPrinter_AnArrayOfARecursiveAliasNamedBareTakesNoParens: an import type is not a plain name and keeps them.
func TestDeclPrinter_AnArrayOfARecursiveAliasNamedBareTakesNoParens(t *testing.T) {
	printer, nodes := spellNodes(t, spellSource)
	mustPrint(t, printer, nodes["Forest"], nil)
	for spelling, want := range map[string]string{"Tree": "{trees: Tree[]}", `import("./x.js").Tree`: `{trees: (import("./x.js").Tree)[]}`} {
		if printed := mustPrint(t, printer, nodes["Forest"], func(string) string { return spelling }); printed.Text != want {
			t.Errorf("Forest spelled %s prints %q, want %q", spelling, printed.Text, want)
		}
	}
}

// TestDeclPrinter_ANamespacedClassIsWrittenAsPrinted: a class whose name the file binds is not re-indented.
func TestDeclPrinter_ANamespacedClassIsWrittenAsPrinted(t *testing.T) {
	printed := assertDeclIDsIn(t, map[string]string{
		"lib.ts":  "export declare class Holder { name: string; size: number }\n",
		"main.ts": "import type { Holder as Kept } from './lib';\nexport type Holder = {kept: Kept};\n",
	}, "Holder")
	assertContainsAll(t, printed, "export declare namespace Holder$2 {\nclass Holder {\n  name: string;\n  size: number;\n}\n}", "{kept: Holder$2.Holder}")
}
