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
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// typeModules prints the named aliases of main.ts and every module they reach, keyed by type id, placeholders as T_<id>.
func typeModules(t *testing.T, source string, names ...string) (roots map[string]string, modules map[string]string) {
	t.Helper()
	prog, session, cwd := setupConvert(t, map[string]string{"main.ts": source})
	defer session.Close()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts"))
	typeChecker := session.Checker()
	printer := convert.NewTypeModulePrinter(session.Cache().NodeByID)
	spell := func(key string) string {
		id, ok := typeprint.TypeModuleID(key)
		if !ok {
			t.Fatalf("unexpected placeholder %q", key)
		}
		return "T_" + id
	}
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
		text, _, err := printer.TypeModuleText(node)
		if err != nil {
			t.Fatalf("print %s: %v", node.ID, err)
		}
		modules[node.ID] = typeprint.ReplaceDeclRefs(text, spell)
		for _, key := range typeprint.DeclRefKeys(text) {
			id, _ := typeprint.TypeModuleID(key)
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
	if got := modules[roots["C"]]; got != "{id: number; opened: Date}" {
		t.Errorf("class module = %q, want its public data members", got)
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

func TestWireTypeModulePrinter_EveryKind(t *testing.T) {
	const wireSource = `
export class Box { constructor(public readonly id: number, public opened: Date, private secret: string) {} }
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

	spellWire := func(key string) string {
		id, ok := typeprint.WireModuleID(key)
		if !ok {
			t.Fatalf("unexpected wire placeholder %q", key)
		}
		return "W_" + id
	}

	shortPrinter := convert.NewWireTypeModulePrinter(session.Cache().NodeByID, schemadoc.WireHooks{})
	payloadText, imports, err := shortPrinter.TypeModuleText(nodes["P"])
	if err != nil {
		t.Fatalf("print Payload wire: %v", err)
	}
	if len(imports) != 0 {
		t.Errorf("wire type should have no format imports, got %v", imports)
	}
	payloadSpelled := typeprint.ReplaceDeclRefs(payloadText, spellWire)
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
	if strings.Contains(payloadSpelled, "readonly") {
		t.Errorf("Payload wire must drop readonly modifiers:\n%s", payloadSpelled)
	}

	fixedPrinter := convert.NewWireTypeModulePrinter(session.Cache().NodeByID, schemadoc.WireHooks{
		FixedTuples:  true,
		AbsentMarker: func(*reflection.RunType) string { return "null" },
	})
	fixedTup, _, err := fixedPrinter.TypeModuleText(nodes["Tup"])
	if err != nil {
		t.Fatalf("print fixed tuple wire: %v", err)
	}
	if fixedTup != "[string, number | null, boolean[]]" {
		t.Errorf("fixed tuple wire = %q, want [string, number | null, boolean[]]", fixedTup)
	}

	// Non-JSON kinds are refused so no W_ module is generated for them.
	for _, refused := range []string{"Sym", "Fn"} {
		if _, _, err := shortPrinter.TypeModuleText(nodes[refused]); err == nil {
			t.Errorf("%s should be refused by wire printer", refused)
		}
	}
}

func TestWireTypeModulePrinter_EnvelopedUnion(t *testing.T) {
	bigNode := &reflection.RunType{ID: "b", Kind: reflection.KindBigInt}
	numNode := &reflection.RunType{ID: "n", Kind: reflection.KindNumber}
	strNode := &reflection.RunType{ID: "s", Kind: reflection.KindString}
	unionNode := &reflection.RunType{
		ID:       "u",
		Kind:     reflection.KindUnion,
		Children: []*reflection.RunType{bigNode, numNode},
	}
	hooks := schemadoc.WireHooks{
		UnionLayout: func(*reflection.RunType) *schemadoc.UnionWireLayout {
			return &schemadoc.UnionWireLayout{
				Wraps:            true,
				HasMergedObjects: true,
				Atomics: []schemadoc.UnionWireAtomic{
					{Index: 0, Node: bigNode},
				},
				MergedProps: []schemadoc.UnionWireProp{
					{Name: "tag", IsSafeName: true, Required: true, Candidates: []*reflection.RunType{strNode}},
					{Name: "val", IsSafeName: true, Required: false, NeedsSubWrap: true, Candidates: []*reflection.RunType{bigNode, numNode}},
				},
			}
		},
	}
	printer := convert.NewWireTypeModulePrinter(func(string) *reflection.RunType { return nil }, hooks)
	text, _, err := printer.TypeModuleText(unionNode)
	if err != nil {
		t.Fatalf("print enveloped union wire: %v", err)
	}
	want := "[0, string] | [-1, {tag: string; val?: [0, string] | [1, number]}]"
	if text != want {
		t.Errorf("enveloped union wire =\n  %s\nwant:\n  %s", text, want)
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

func TestWireTypeModulePrinter_OverlappingIndexSignatures(t *testing.T) {
	strNode := &reflection.RunType{ID: "s", Kind: reflection.KindString}
	numNode := &reflection.RunType{ID: "n", Kind: reflection.KindNumber}
	bigNode := &reflection.RunType{ID: "b", Kind: reflection.KindBigInt}
	unionNode := &reflection.RunType{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{bigNode, numNode}}
	obj := &reflection.RunType{
		ID:   "ov1",
		Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: strNode, Child: unionNode},
			{Kind: reflection.KindIndexSignature, Index: numNode, Child: bigNode},
		},
	}
	hooks := schemadoc.WireHooks{
		UnionLayout: func(*reflection.RunType) *schemadoc.UnionWireLayout {
			return &schemadoc.UnionWireLayout{
				Wraps: true,
				Atomics: []schemadoc.UnionWireAtomic{
					{Index: 0, Node: bigNode},
					{Index: 1, Node: numNode},
				},
			}
		},
	}
	printer := convert.NewWireTypeModulePrinter(func(string) *reflection.RunType { return nil }, hooks)
	text, _, err := printer.TypeModuleText(obj)
	if err != nil {
		t.Fatalf("print overlapping wire index sigs: %v", err)
	}
	spelled := typeprint.ReplaceDeclRefs(text, func(key string) string {
		id, _ := typeprint.WireModuleID(key)
		return "W_" + id
	})
	want := "{[key: string]: W_u | string; [key: number]: string}"
	if spelled != want {
		t.Errorf("overlapping wire index sigs = %q, want %q", spelled, want)
	}
}
