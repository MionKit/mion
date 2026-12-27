package convert_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// printDecls prints each named declaration of main.ts through the declaration printer into one standalone file.
func printDecls(t *testing.T, source string, names ...string) string {
	t.Helper()
	return printDeclsIn(t, map[string]string{"main.ts": source}, names...)
}

// printDeclsIn is printDecls over a full sources map; main.ts holds the declarations.
func printDeclsIn(t *testing.T, sources map[string]string, names ...string) string {
	t.Helper()
	prog, session, cwd := setupConvert(t, sources)
	defer session.Close()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts"))
	typeChecker := session.Checker()
	printer := convert.NewDeclPrinter(session.Cache().NodeByID)
	nodes := map[string]*reflection.RunType{}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindTypeAliasDeclaration {
			continue
		}
		name := statement.Name().Text()
		if !slices.Contains(names, name) {
			continue
		}
		symbol := typeChecker.GetSymbolAtLocation(statement.Name())
		node := session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(typeChecker, symbol))
		if _, err := printer.Print(node, nil); err != nil {
			t.Fatalf("print %s: %v", name, err)
		}
		nodes[name] = node
	}
	taken := map[string]bool{}
	for _, name := range names {
		taken[name] = true
	}
	placed := convert.LayoutDecls(printer.Decls(), taken)
	spellings := map[string]string{}
	for _, entry := range placed {
		spellings[entry.Decl.Key] = entry.Spelling
	}
	spell := func(key string) string {
		if spelling, ok := spellings[key]; ok {
			return spelling
		}
		return printer.Decl(key).Name
	}
	count := len(printer.Decls())
	lines := printer.FormatImports()
	for _, entry := range placed {
		statement, err := printer.Statement(entry, spell)
		if err != nil {
			t.Fatalf("statement %s: %v", entry.Decl.Key, err)
		}
		lines = append(lines, statement)
	}
	for _, name := range names {
		printed, err := printer.Print(nodes[name], spell)
		if err != nil {
			t.Fatalf("spelled print %s: %v", name, err)
		}
		lines = append(lines, "export type "+name+" = "+printed.Text+";")
	}
	if len(printer.Decls()) != count {
		t.Fatalf("a spelled print added a declaration")
	}
	return strings.Join(lines, "\n") + "\n"
}

// assertDeclIDs: every printed declaration resolves to the id of the original it was printed from.
func assertDeclIDs(t *testing.T, source string, names ...string) string {
	t.Helper()
	return assertDeclIDsIn(t, map[string]string{"main.ts": source}, names...)
}

// assertDeclIDsIn is assertDeclIDs over a full sources map, the printed main.ts beside the same other files.
func assertDeclIDsIn(t *testing.T, sources map[string]string, names ...string) string {
	t.Helper()
	printed := printDeclsIn(t, sources, names...)
	withPrinted := maps.Clone(sources)
	withPrinted["main.ts"] = printed
	original := declIDsIn(t, sources)
	again := declIDsIn(t, withPrinted)
	for _, name := range names {
		if original[name] == "" || original[name] != again[name] {
			t.Errorf("%s: printed id %q, original %q\n%s", name, again[name], original[name], printed)
		}
	}
	return printed
}

func TestDeclPrinter_ClassKeepsItsIDWithMembersMethodsAndPrivateFields(t *testing.T) {
	printed := assertDeclIDs(t, `export declare class Money {
  #private;
  private hidden;
  private readonly sealed;
  protected cents: number;
  amount: number;
  readonly currency: string;
  get rounded(): number;
  get label(): string; set label(value: string);
  add(other: Money): Money;
  map<T>(fn: (value: number) => T): T[];
  onChange: (value: number) => void;
  maybe?(): void;
  static zero(): Money;
}
export type Wallet = {main: Money; history: Money[]};
`, "Wallet")
	if !strings.Contains(printed, "export declare class Money") || !strings.Contains(printed, "#private;") {
		t.Errorf("the class must print by its own name with its private marker:\n%s", printed)
	}
}

// Statics come from a Go map: every fresh session must still give each node the same id in the same place.
func TestSerialize_StaticMemberIDsAreTheSameEverySession(t *testing.T) {
	source := `export declare class Money {
  #private;
  amount: number;
  add(other: Money): Money;
  static #count;
  static readonly ZERO: Money;
  static zero(): Money;
  static from(cents: number): Money;
  static get count(): number;
}
export type Wallet = {main: Money; history: Money[]};
`
	first := walkedIDs(t, source, "Wallet")
	if !strings.Contains(first, "static zero") || !strings.Contains(first, "static from") {
		t.Fatalf("the walk must reach the static members:\n%s", first)
	}
	for run := range 6 {
		if again := walkedIDs(t, source, "Wallet"); again != first {
			t.Fatalf("session %d gave other ids:\n%s\nfirst session:\n%s", run+2, again, first)
		}
	}
}

// A static the member loop drops (`static #x`) must not take the slot a projected static's id is made from.
func TestSerialize_DroppedStaticKeepsOtherStaticIDs(t *testing.T) {
	const tail = `
  static zero(): Money;
}
export type Wallet = {main: Money};
`
	plain := walkedIDs(t, "export declare class Money {"+tail, "Wallet")
	withPrivate := walkedIDs(t, "export declare class Money {\n  static #count;"+tail, "Wallet")
	if plain != withPrivate || !strings.Contains(plain, "static zero") {
		t.Errorf("a dropped `static #count` moved the other ids:\n%s\nwithout it:\n%s", withPrivate, plain)
	}
}

// walkedIDs serializes the named alias of main.ts in a fresh session and lists every reached node in walk order.
func walkedIDs(t *testing.T, source, name string) string {
	t.Helper()
	prog, session, cwd := setupConvert(t, map[string]string{"main.ts": source})
	defer session.Close()
	typeChecker := session.Checker()
	for _, statement := range prog.SourceFile(tspath.ResolvePath(cwd, "main.ts")).Statements.Nodes {
		if statement.Kind != ast.KindTypeAliasDeclaration || statement.Name().Text() != name {
			continue
		}
		symbol := typeChecker.GetSymbolAtLocation(statement.Name())
		root := session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(typeChecker, symbol))
		var lines []string
		reflection.WalkGraph(root, session.Cache().NodesView(), func(node *reflection.RunType) reflection.WalkAction {
			static := ""
			if node.IsStatic {
				static = "static "
			}
			lines = append(lines, node.ID+" "+static+node.Name)
			return reflection.WalkContinue
		})
		return strings.Join(lines, "\n")
	}
	t.Fatalf("no alias %s", name)
	return ""
}

func TestDeclPrinter_ClassAccessorsKeepTheirForm(t *testing.T) {
	printed := assertDeclIDs(t, `export declare class Doors {
  get read(): number;
  get both(): string; set both(value: string);
  set write(value: boolean);
  get mixed(): string; set mixed(value: number);
  get action(): () => void;
  accessor auto: number;
  private get hidden();
  private get hiddenPair(); private set hiddenPair(value);
}
export interface Plain { get read(): number; get both(): string; set both(value: string) }
export type Holder = {
  doors: Doors;
  picked: Pick<Doors, 'read' | 'both'>;
  partial: Partial<Doors>;
  frozen: Readonly<Doors>;
  plain: Plain;
};
`, "Holder")
	for _, want := range []string{"get read(): number", "get both(): string; set both(value: string)", "set write(value: boolean)"} {
		if !strings.Contains(printed, want) {
			t.Errorf("missing %q:\n%s", want, printed)
		}
	}
	for _, invented := range []string{"set read(", "get write("} {
		if strings.Contains(printed, invented) {
			t.Errorf("invented accessor %q:\n%s", invented, printed)
		}
	}
}

func TestDeclPrinter_InheritedMembersFlattenIntoTheClass(t *testing.T) {
	assertDeclIDs(t, `export declare class Base { id: string; touch(at: Date): void }
export declare class Item extends Base { name: string }
export type Holder = {item: Item};
`, "Holder")
}

func TestDeclPrinter_ErrorSubclassKeepsItsGuardedMembers(t *testing.T) {
	assertDeclIDs(t, `export declare class AppError extends Error { code: number }
export type Failure = {error: AppError};
`, "Failure")
}

func TestDeclPrinter_EnumsAndEnumMembers(t *testing.T) {
	printed := assertDeclIDs(t, `export enum Role { Admin = 'admin', User = 'user' }
export enum Level { Low, High = 5 }
export type Access = {role: Role; level: Level; admin: Role.Admin};
`, "Access")
	if !strings.Contains(printed, "export declare enum Role") {
		t.Errorf("the enum must print by its own name:\n%s", printed)
	}
}

func TestDeclPrinter_EnumMembersWithNoPlainNumber(t *testing.T) {
	printed := assertDeclIDs(t, `export enum Odd { None = 0 / 0, Top = 1 / 0, Low = -1 / 0, One = 1 }
export type Holder = {odd: Odd};
`, "Holder")
	assertContainsAll(t, printed, "Low = -1e999, None = 0 / 0, One = 1, Top = 1e999")
}

func TestDeclPrinter_UniqueSymbolKeysAndWellKnownSymbols(t *testing.T) {
	printed := assertDeclIDs(t, `declare const brand: unique symbol;
export type UserId = string & {[brand]: 'UserId'};
export interface Bag { [Symbol.iterator](): Iterator<number>; size: number }
export type Holder = {id: UserId; bag: Bag};
`, "Holder")
	if !strings.Contains(printed, "declare const brand: unique symbol;") {
		t.Errorf("a symbol key must declare its symbol under the same name:\n%s", printed)
	}
}

func TestDeclPrinter_UniqueSymbolTypesPrintAsTypeofTheirKey(t *testing.T) {
	printed := assertDeclIDs(t, `declare const tag: unique symbol;
export type Keys = {k: keyof string; own: typeof tag; it: typeof Symbol.iterator};
`, "Keys")
	assertContainsAll(t, printed, "typeof Symbol.iterator", "declare const tag: unique symbol;", "typeof tag")
}

func TestDeclPrinter_UserSymbolNamedLikeAPlatformOneAsAKey(t *testing.T) {
	assertUserAndPlatformSymbolsDiffer(t, `declare const iterator: unique symbol;
export type User = {[iterator]: string};
export type Platform = {[Symbol.iterator]: string};
`, "[iterator]: string", "[Symbol.iterator]: string")
}

func TestDeclPrinter_UserSymbolNamedLikeAPlatformOneAsATypeofType(t *testing.T) {
	assertUserAndPlatformSymbolsDiffer(t, `declare const iterator: unique symbol;
export type User = {tag: typeof iterator};
export type Platform = {tag: typeof Symbol.iterator};
`, "tag: typeof iterator", "tag: typeof Symbol.iterator")
}

func assertUserAndPlatformSymbolsDiffer(t *testing.T, source, userText, platformText string) {
	t.Helper()
	printed := assertDeclIDs(t, source, "User", "Platform")
	assertContainsAll(t, printed, "declare const iterator: unique symbol;", userText, platformText)
	if ids := declIDsIn(t, map[string]string{"main.ts": source}); ids["User"] == ids["Platform"] {
		t.Errorf("a user `iterator` must not share the id of `Symbol.iterator`: %q", ids["User"])
	}
}

func TestDeclPrinter_RecursiveShapesPrintAsNamedAliases(t *testing.T) {
	assertDeclIDs(t, `export interface TreeNode { value: string; children: TreeNode[]; parent?: TreeNode }
export type Json = string | number | boolean | null | Json[] | {[key: string]: Json};
export type Holder = {tree: TreeNode; json: Json};
`, "Holder")
}

// TestDeclPrinter_AMutualCycleKeepsItsIDsFromEitherEnd: the serializer flags whichever end it met first.
func TestDeclPrinter_AMutualCycleKeepsItsIDsFromEitherEnd(t *testing.T) {
	assertDeclIDs(t, `export interface Order { lines: Line[] }
export interface Line { order: Order; sku: string }
export type FromOrder = {order: Order};
`, "FromOrder")
	assertDeclIDs(t, `export interface Order { lines: Line[] }
export interface Line { order: Order; sku: string }
export type FromLine = {line: Line};
`, "FromLine")
}

func TestDeclPrinter_GenericsPrintTheirInstantiation(t *testing.T) {
	assertDeclIDs(t, `export interface Page<T> { items: T[]; total: number; first(): T | undefined }
export declare class Box<T> { value: T; get<K>(key: K): T }
export type Holder = {users: Page<{id: string}>; box: Box<number>; other: Box<string>};
`, "Holder")
}

func TestDeclPrinter_NonEnumerableMembers(t *testing.T) {
	assertDeclIDs(t, `export interface Meta {
  /** @nonEnumerable */
  cached?: string;
  name: string;
}
export type Holder = {meta: Meta};
`, "Holder")
}

func TestDeclPrinter_NativesFormatsTuplesAndFunctions(t *testing.T) {
	printed := assertDeclIDs(t, `import type * as TF from '@mionjs/run-types/formats';
export interface Event {
  at: Date;
  tags: Set<string>;
  scores: Map<string, number>;
  link: URL;
  email: TF.Email;
  pair: readonly [name: string, count?: number];
  handler: (input: string, ...rest: number[]) => Promise<boolean>;
  data: Uint8Array;
  [key: string]: unknown;
}
export type Holder = {event: Event};
`, "Holder")
	if !strings.Contains(printed, "import type { TypeFormat } from '@mionjs/run-types';") {
		t.Errorf("a format brand needs its import:\n%s", printed)
	}
}

// assertEveryAliasRefuses prints each type alias of source in order: each must refuse, and no declaration stays.
func assertEveryAliasRefuses(t *testing.T, source string) {
	t.Helper()
	prog, session, cwd := setupConvert(t, map[string]string{"main.ts": source})
	defer session.Close()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts"))
	printer := convert.NewDeclPrinter(session.Cache().NodeByID)
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindTypeAliasDeclaration {
			continue
		}
		symbol := session.Checker().GetSymbolAtLocation(statement.Name())
		node := session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(session.Checker(), symbol))
		if printed, err := printer.Print(node, nil); err == nil {
			t.Errorf("%s names a refused class, printed %q", statement.Name().Text(), printed.Text)
		}
	}
	if decls := printer.Decls(); len(decls) != 0 {
		t.Errorf("no declaration may stay naming a refused one, got %+v", decls[0])
	}
}

// TestDeclPrinter_ARefusedClassBodyRefusesEveryUse: a class whose body cannot print is never left as an empty declaration.
func TestDeclPrinter_ARefusedClassBodyRefusesEveryUse(t *testing.T) {
	assertEveryAliasRefuses(t, `import type {TypeFormat} from '@mionjs/run-types';
export declare class Odd { value: TypeFormat<string, 'notAFormat', {}> }
export type First = {odd: Odd};
export type Second = {again: Odd};
`)
}

// TestDeclPrinter_ARefusedClassRefusesTheClassesItsBodyCollected: Fine, collected inside Odd's body, names Odd.
func TestDeclPrinter_ARefusedClassRefusesTheClassesItsBodyCollected(t *testing.T) {
	assertEveryAliasRefuses(t, `import type {TypeFormat} from '@mionjs/run-types';
export declare class Odd { b: Fine; z: TypeFormat<string, 'notAFormat', {}> }
export declare class Fine { odd: Odd; n: number }
export type First = {odd: Odd};
export type Second = {fine: Fine};
`)
}

// TestDeclPrinter_ARefusedClassRefusesItsUseWithParams: Fine with params shares Fine's declaration, dropped with Odd.
func TestDeclPrinter_ARefusedClassRefusesItsUseWithParams(t *testing.T) {
	assertEveryAliasRefuses(t, `import type {TypeFormat} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
export declare class Odd { b: Fine; s: TF.FormattedObject<Fine, {minProperties: 1}>; z: TypeFormat<string, 'notAFormat', {}> }
export declare class Fine { odd: Odd; n: number }
export type First = {odd: Odd};
export type Second = {s: TF.FormattedObject<Fine, {minProperties: 1}>};
`)
}

// TestDeclPrinter_TheCacheKeepsCheckerTypesOnlyWhenAsked: a build's cache never pins checker types past a program swap.
func TestDeclPrinter_TheCacheKeepsCheckerTypesOnlyWhenAsked(t *testing.T) {
	prog, session, cwd := setupConvert(t, map[string]string{"main.ts": "export type H = {a: string};\n"})
	defer session.Close()
	statement := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts")).Statements.Nodes[0]
	tsType := checker.Checker_getDeclaredTypeOfSymbol(session.Checker(), session.Checker().GetSymbolAtLocation(statement.Name()))
	plain := runtype.NewCache(session.Checker(), runtype.Options{})
	if plain.TypeByID(plain.AssignID(tsType)) != nil {
		t.Errorf("a cache that did not ask keeps no checker type")
	}
	keeping := runtype.NewCache(session.Checker(), runtype.Options{})
	keeping.KeepTypes()
	id := keeping.AssignID(tsType)
	if keeping.TypeByID(id) != tsType {
		t.Errorf("a cache that asked keeps the type behind each id")
	}
	keeping.Rebind(session.Checker())
	if keeping.TypeByID(id) != nil {
		t.Errorf("a program swap drops the kept types")
	}
}

func TestDeclPrinter_AbstractClassesAndClassIndexSignatures(t *testing.T) {
	printed := assertDeclIDs(t, `export declare abstract class Shape {
  [key: string]: unknown;
  readonly [index: number]: string;
  abstract area(): number;
  name: string;
}
export declare class Square extends Shape { area(): number; side: number }
export type Holder = {shape: Shape; square: Square};
`, "Holder")
	assertContainsAll(t, printed, "export declare abstract class Shape", "readonly [key: number]: string;", "abstract area(): number;")
}

func assertContainsAll(t *testing.T, text string, wanted ...string) {
	t.Helper()
	for _, fragment := range wanted {
		if !strings.Contains(text, fragment) {
			t.Errorf("missing %q in:\n%s", fragment, text)
		}
	}
}

// TestDeclPrinter_LayoutKeepsTheNamesTheFileAlreadyBinds: a printed class named like a format import moves into a namespace.
func TestDeclPrinter_LayoutKeepsTheNamesTheFileAlreadyBinds(t *testing.T) {
	placed := convert.LayoutDecls([]*convert.PrintedDecl{{Key: "c:1", Kind: convert.DeclClass, Name: "TF"}}, map[string]bool{"TF": true})
	if len(placed) != 1 || placed[0].Spelling != "TF$2.TF" {
		t.Errorf("got %+v", placed)
	}
}

func TestDeclPrinter_StructuralParamsOnAnyObjectOrCollection(t *testing.T) {
	printed := assertDeclIDs(t, `import type * as TF from '@mionjs/run-types/formats';
export declare class Box {
  width: number;
}
export type Bare = TF.FormattedObject<object, {propertyNames: TF.String<{maxLength: 1}>}>;
export type Pair = TF.FormattedArray<[number, number], {uniqueItems: true}>;
export type Frozen = TF.FormattedArray<readonly [number, string], {contains: string}>;
export type Sized = TF.FormattedObject<Box, {minProperties: 1}>;
export type Boxes = {plain: Box; sized: TF.FormattedObject<Box, {minProperties: 1}>};
export type Listed = TF.FormattedArray<unknown[], {contains: TF.FormattedObject<object, {minProperties: 2}>}>;
export type Lookup = TF.FormattedMap<Map<string, number>, {minItems: 1}>;
export type Tags = TF.FormattedSet<Set<string>, {maxItems: 3}>;
export type Tail = TF.FormattedArray<[number, ...number[]], {maxItems: 3}>;
export type Counted = TF.FormattedObject<[number, string], {minProperties: 1}>;
export type Keyed = {a: string; [k: symbol]: Box};
export declare class Vault {
  #secret;
  next?: Vault;
  static made: number;
}
export type Vaults = {sized: TF.FormattedObject<Vault, {maxProperties: 3}>; noted: Vault & {readonly __note: 'x'}; plain: Vault};
export type ObjectBrandTwice = TF.FormattedArray<TF.FormattedObject<string[], {minProperties: 1}>, {contains: string}>;
export type ArrayBrandTwice = TF.FormattedArray<TF.FormattedObject<string[], {propertyNames: TF.String<{maxLength: 1}>}>, {maxItems: 3}>;
`, "Bare", "Pair", "Frozen", "Sized", "Boxes", "Listed", "Vaults", "Lookup", "Tags", "Tail", "Counted", "Keyed", "ObjectBrandTwice", "ArrayBrandTwice")
	// Each wrapper prints its own params only.
	for _, expected := range []string{
		"TF.FormattedObject<TF.FormattedArray<string[], {contains: string}>, {minProperties: 1}>",
		"TF.FormattedObject<TF.FormattedArray<string[], {maxItems: 3}>, {propertyNames: TF.String<{maxLength: 1}>}>",
	} {
		if !strings.Contains(printed, expected) {
			t.Errorf("missing %s:\n%s", expected, printed)
		}
	}
	for _, name := range []string{"class Box", "class Vault"} {
		if count := strings.Count(printed, name); count != 1 {
			t.Errorf("%s with and without params is one declaration, got %d:\n%s", name, count, printed)
		}
	}
}
