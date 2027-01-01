package convert_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typeModules prints the named aliases of main.ts and every module they reach, keyed by type id.
func typeModules(t *testing.T, source string, names ...string) (roots, modules map[string]string) {
	t.Helper()
	prog, session, cwd := setupConvert(t, fuzzSources(source))
	defer session.Close()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts"))
	typeChecker := session.Checker()
	printer := convert.NewTypeModulePrinter(session.Cache().NodeByID)
	roots, modules = map[string]string{}, map[string]string{}
	var queue []*reflection.RunType
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindTypeAliasDeclaration || !slices.Contains(names, statement.Name().Text()) {
			continue
		}
		symbol := typeChecker.GetSymbolAtLocation(statement.Name())
		node := session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(typeChecker, symbol))
		roots[statement.Name().Text()] = node.ID
		queue = append(queue, node)
	}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if _, done := modules[node.ID]; done {
			continue
		}
		text, named, err := printer.TypeModuleText(node)
		if err != nil {
			t.Fatalf("print %s: %v", node.ID, err)
		}
		modules[node.ID] = text
		for _, id := range named {
			queue = append(queue, session.Cache().NodeByID(id))
		}
	}
	return roots, modules
}

const typeModuleSource = `
export interface Address { street: string; zip: number; tags?: string[] }
export class Account { constructor(public id: number, public opened: Date, private secret: string) {} close(): void {} }
export enum Role { Admin = 'admin', User = 'user' }
export interface User {
  id: number; name: string; email?: string; createdAt: Date; address: Address; account: Account; role: Role;
  lookup: Map<string, Address>; greet(): string; onClick: () => void; [Symbol.iterator]: () => Iterator<number>;
}
export interface TreeNode { value: string; children: TreeNode[] }
export type U = User; export type A = Address; export type T = TreeNode; export type R = Role; export type C = Account;
`

func TestTypeModulePrinter_ChildrenAreReferences(t *testing.T) {
	roots, modules := typeModules(t, typeModuleSource, "U", "A")
	user, address := modules[roots["U"]], roots["A"]
	if strings.Count(user, "T_"+address) != 2 {
		t.Errorf("Address should print once, referenced twice from User:\n%s", user)
	}
	if strings.Contains(user, "street") {
		t.Errorf("a child's members leaked into its parent:\n%s", user)
	}
	if !strings.Contains(user, "createdAt: Date") || !strings.Contains(user, "lookup: Map<string, T_"+address+">") {
		t.Errorf("platform classes should print inline:\n%s", user)
	}
	if got := modules[address]; got != "{street: string; tags?: T_"+idOfArray(t, modules, "string")+"; zip: number}" {
		t.Errorf("Address module = %q", got)
	}
}

func TestTypeModulePrinter_DataOnly(t *testing.T) {
	roots, modules := typeModules(t, typeModuleSource, "U", "R", "C")
	user := modules[roots["U"]]
	for _, dropped := range []string{"greet", "onClick", "Symbol", "iterator"} {
		if strings.Contains(user, dropped) {
			t.Errorf("non-data member %q printed:\n%s", dropped, user)
		}
	}
	if got := modules[roots["R"]]; got != "'admin' | 'user'" {
		t.Errorf("enum module = %q, want its value union", got)
	}
	// JSON.stringify writes private and protected fields, so the value type the encoders read has them.
	if got := modules[roots["C"]]; got != "{id: number; opened: Date; secret: string}" {
		t.Errorf("class module = %q, want every data field the encoders read", got)
	}
}

func TestTypeModulePrinter_RecursionClosesThroughAReference(t *testing.T) {
	roots, modules := typeModules(t, typeModuleSource, "T")
	tree := roots["T"]
	children := ""
	for id, text := range modules {
		if text == "T_"+tree+"[]" {
			children = id
		}
	}
	if children == "" || modules[tree] != "{children: T_"+children+"; value: string}" {
		t.Errorf("recursive modules:\n%v", modules)
	}
}

// idOfArray finds the module printing `<item>[]`.
func idOfArray(t *testing.T, modules map[string]string, item string) string {
	t.Helper()
	for id, text := range modules {
		if text == item+"[]" {
			return id
		}
	}
	t.Fatalf("no %s[] module in %v", item, modules)
	return ""
}

// The wire type of reflected source: the hand-built nodes of typefunctions/json_wire_type_test.go, from a real program.
func TestCloneWireTypePrinter_ReflectedSource(t *testing.T) {
	const wireSource = `
export class Box { #hidden = 1; constructor(public readonly id: number, public opened: Date, private secret: string) {} }
export interface Payload {
  readonly id: number;
  when: Date;
  link: URL;
  big: bigint;
  litBig: 42n;
  tags: Set<string>;
  lookup: Map<string, Date>;
  box: Box;
  readonly opt?: string;
}
export type P = Payload;
export type B = Box;
export type Tup = [string, number?, ...boolean[]];
export type Sym = symbol;
export type Fn = () => void;
`
	prog, session, cwd := setupConvert(t, map[string]string{"main.ts": wireSource})
	defer session.Close()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts"))
	typeChecker := session.Checker()

	nodes := map[string]*reflection.RunType{}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindTypeAliasDeclaration {
			continue
		}
		symbol := typeChecker.GetSymbolAtLocation(statement.Name())
		nodes[statement.Name().Text()] = session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(typeChecker, symbol))
	}

	shortPrinter := typefunctions.NewCloneWireTypePrinter(session.Cache().NodeByID, typefunctions.RenderOpts{}, "W_")
	payloadSpelled, _, err := shortPrinter.Text(nodes["P"])
	if err != nil {
		t.Fatalf("print Payload wire: %v", err)
	}
	for _, want := range []string{
		"big: string",
		"litBig: '42'",
		"link: string",
		"when: string",
		"tags: string[]",
		"lookup: [string, string][]",
		"id: number",
		"opt?: string",
	} {
		if !strings.Contains(payloadSpelled, want) {
			t.Errorf("Payload wire missing %q:\n%s", want, payloadSpelled)
		}
	}
	boxText, _, err := shortPrinter.Text(nodes["B"])
	if err != nil || boxText != "{id: number; opened: string; secret: string}" {
		t.Errorf("Box wire = %q, %v; want its private field, never #hidden (JSON.stringify writes the one, not the other)", boxText, err)
	}
	if strings.Contains(payloadSpelled, "readonly") {
		t.Errorf("Payload wire must drop readonly modifiers:\n%s", payloadSpelled)
	}

	fixedPrinter := typefunctions.NewCloneWireTypePrinter(session.Cache().NodeByID, typefunctions.RenderOpts{FixedTuples: true}, "W_")
	fixedTup, _, err := fixedPrinter.Text(nodes["Tup"])
	if err != nil {
		t.Fatalf("print fixed tuple wire: %v", err)
	}
	if fixedTup != "[string, number | null, boolean[]]" {
		t.Errorf("fixed tuple wire = %q, want [string, number | null, boolean[]]", fixedTup)
	}

	// No encoder writes a non-JSON kind: its wire is null in every target.
	for _, nonData := range []string{"Sym", "Fn"} {
		if text, _, err := shortPrinter.Text(nodes[nonData]); err != nil || text != "null" {
			t.Errorf("%s wire = %q, %v; want null", nonData, text, err)
		}
	}
}

// TestTypeModulePrinter_SymbolLiteralAndMiddleRest: both used to fall back to unknown silently.
func TestTypeModulePrinter_SymbolLiteralAndMiddleRest(t *testing.T) {
	roots, modules := typeModules(t, `
const hello = Symbol('hello');
export type S = typeof hello;
export type M = [boolean, ...string[], number];
`, "S", "M")
	if got := modules[roots["S"]]; got != "symbol" {
		t.Errorf("a unique symbol prints as symbol, got %q", got)
	}
	if got := modules[roots["M"]]; got != "[boolean, ...string[], number]" {
		t.Errorf("a middle rest prints as written, got %q", got)
	}
}

func TestTypeModulePrinter_DataOnlyClassAccessorsAndAbstract(t *testing.T) {
	roots, modules := typeModules(t, `
abstract class Base {
  abstract get id(): number;
  name: string = '';
  set secret(_v: string) {}
}
type T = Base;
`, "T")
	got := modules[roots["T"]]
	if strings.Contains(got, "abstract") || strings.Contains(got, "get ") || strings.Contains(got, "set ") {
		t.Errorf("DataOnly class type module must not emit abstract/get/set:\n%s", got)
	}
	if !strings.Contains(got, "id: number") || !strings.Contains(got, "secret?: string") {
		t.Errorf("DataOnly class type module missing expected properties:\n%s", got)
	}
}

// T_ prints a template or formatted key as string, as generated code indexes with it; validation checks it.
func TestTypeModulePrinter_TemplateKeysPrintAsString(t *testing.T) {
	roots, modules := typeModules(t, `
import type * as TF from '@mionjs/run-types/formats';
export type Formats = Record<TF.Email | TF.UUIDv4, number>;
export type FormatField = {id: string; [k: TF.Email]: boolean};
export type One = Record<`+"`id_${number}`"+`, number>;
export type Two = {readonly [k: `+"`a_${string}`"+`]: number; readonly [k: `+"`b_${string}`"+`]: string};
export type RoMix = {readonly [k: `+"`a_${string}`"+`]: number; [k: `+"`b_${string}`"+`]: string};
export type Mixed = {[k: string]: string; [k: `+"`n_${string}`"+`]: number};
export type Hybrid = {id: string; [k: `+"`d_${string}`"+`]: boolean};
export type Opt = {id?: string; [k: `+"`d_${string}`"+`]: boolean};
`, "Formats", "FormatField", "One", "Two", "RoMix", "Mixed", "Hybrid", "Opt")
	for name, want := range map[string]string{
		"Formats":     "{[key: string]: number}",
		"FormatField": "{id: string; [key: string]: boolean | string}",
		"One":         "Record<string, number>",
		"Two":         "{readonly [key: string]: number | string}",
		// Merged keys stay readonly only when every one is.
		"RoMix": "{[key: string]: number | string}",
		"Mixed": "{[key: string]: string | number}",
		// A declared field must fit the string signature: its type joins the union, `undefined` too when optional.
		"Hybrid": "{id: string; [key: string]: boolean | string}",
		"Opt":    "{id?: string; [key: string]: boolean | string | undefined}",
	} {
		if got := modules[roots[name]]; got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// TypeScript refuses a second index signature of one key, and a brand or a case type prints as its base.
func TestTypeModulePrinter_PrintsEachKeyOnce(t *testing.T) {
	roots, modules := typeModules(t, `
import type * as TF from '@mionjs/run-types/formats';
type Code = string & {readonly __brand: 'Code'};
type Age = number & {readonly __brand: 'Age'};
export type Text = {[k: Uppercase<string>]: number; [k: string]: number};
export type Dates = {readonly [k: Code]: Date; readonly [k: string]: Date};
export type Branded = {readonly [k: Code]: number; [k: string]: number};
export type Numbers = {[k: number]: string; [k: Age]: string};
export type Small = {[k: number]: string; [k: TF.Int8]: 'a'};
export type Both = {[k: number]: string; [k: Code]: string; [k: string]: string};
export type Alone = Record<Code, number>;
export type Beside = {at: Date; [k: Code]: Date};
export type Mixed = {at: string; [k: Code]: Date};
export type Apart = {[k: number]: 'a'; [k: string]: string};
export type Joined = Record<string, 'a'> & Record<number, string>;
`, "Text", "Dates", "Branded", "Numbers", "Small", "Both", "Apart", "Alone", "Beside", "Mixed", "Joined")
	for name, want := range map[string]string{
		"Text":    "{[key: string]: number}",
		"Dates":   "{readonly [key: string]: Date}",
		"Branded": "{[key: string]: number}",
		"Numbers": "{[key: number]: string}",
		"Small":   "{[key: number]: string | 'a'}",
		"Both":    "{[key: number]: string; [key: string]: string}",
		"Alone":   "Record<string, number>",
		"Beside":  "{at: Date; [key: string]: Date}",
		"Mixed":   "{at: string; [key: string]: Date | string}",
		"Apart":   "{[key: number]: 'a'; [key: string]: string}",
		// TypeScript refuses a number key with a wider value than the text key in one object.
		"Joined": "{[key: string]: 'a' | string; [key: number]: string}",
	} {
		if got := modules[roots[name]]; got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// TestTypeModulePrinter_DropsValueHoldingNonDataInside: a member whose value holds non-data deeper inside is left
// out, as the decoders and the wire type leave it out, and so is such a union option; data members stay.
func TestTypeModulePrinter_DropsValueHoldingNonDataInside(t *testing.T) {
	const source = `
export interface Inner { s: symbol }
export interface Holder { a: string; tags: symbol[]; inner: Inner; byId: Map<string, () => void>; u: symbol[] | string }
export type H = Holder;
`
	roots, modules := typeModules(t, source, "H")
	holder := modules[roots["H"]]
	union := regexp.MustCompile(`^\{a: string; u: T_(\S+)\}$`).FindStringSubmatch(holder)
	if union == nil {
		t.Fatalf("holder module = %q, want only a and u", holder)
	}
	if got := modules[union[1]]; got != "string" {
		t.Errorf("union module = %q, want only its data option", got)
	}
}
