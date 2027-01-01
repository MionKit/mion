package resolver_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const textTypesHeader = "interface Brand {readonly __brand: 'B'}\ninterface Other {other: 'O'}\n" +
	"type Id = `id-${string}` & {readonly __brand: 'Id'};\n" +
	"type Two = `${string}@${string}` & `a${string}`;\n" + `type Count = number & Brand;
type Colour = ('red' & Brand) | ('blue' & Brand);
enum Num {A, B}
enum Word {A = 'a', B = 'b'}
type Mine<T> = {[K in keyof T]: T[K]};
type Alias<T> = Partial<T>;
type Nested<T> = Readonly<Alias<T>>;
type OrNull<T> = {[K in keyof T]: T[K] | null};
type Loose<T> = {[K in keyof T]?: unknown};
type NoBrand<T> = {[K in keyof T as Exclude<K, '__brand'>]: T[K]};
type Tag<T> = {[K in keyof T as Extract<K, '__brand'>]: T[K]};
type Flags<T> = {[K in keyof T]: boolean};
type DeepPartial<T> = {[K in keyof T]?: DeepPartial<T[K]>};
`

// textTwins pairs a type with the one mion reads it as, under one id.
var textTwins = []struct{ typeText, twin string }{
	{"Uppercase<string>", "string"},
	{"Lowercase<string>", "string"},
	{"Capitalize<string>", "string"},
	{"Uncapitalize<string>", "string"},
	{"Uppercase<Lowercase<string>>", "string"},
	{"Uppercase<`${number}`>", "string"},
	{"`${Uppercase<string>}`", "string"},
	{"Two", "string"},
	{"Uppercase<string> & Lowercase<string>", "string"},
	{"Uppercase<string> & `A${string}`", "`A${string}`"},
	{"`A${string}` & Uppercase<string>", "`A${string}`"},
	{"Uppercase<`a${string}`>", "`A${string}`"},
	{"Uppercase<string> & Brand", "string & Brand"},
	{"Two & Brand", "string & Brand"},
	{"Uppercase<string> & `A${string}` & Brand", "`A${string}` & Brand"},
	{"Uppercase<'a' | `b${string}`>", "'A' | `B${string}`"},
	{"Uppercase<string> | Date", "string | Date"},
	{"{c: Uppercase<string>; d?: Two}", "{c: string; d?: string}"},

	{"`x-${Id}`", "`x-id-${string}`"},
	{"`x-${`y-${Id}` & Brand}`", "`x-y-id-${string}`"},
	{"`${Id}/${Id}`", "`id-${string}/id-${string}`"},
	{"`x-${Uppercase<string>}`", "`x-${string}`"},
	{"`x-${Uppercase<`a${string}`>}`", "`x-A${string}`"},
	{"`x-${Two}`", "`x-${string}`"},
	{"`x-${Uppercase<string> & Brand}`", "`x-${string}`"},
	{"`x-${string & Brand}`", "`x-${string}`"},
	{"`${string & Brand}`", "string"},
	// Without params the format has no rule to lose.
	{"`x-${TF.String}`", "`x-${string}`"},
	{"`x-${Count}`", "`x-${number}`"},
	{"`x-${TF.Number}`", "`x-${number}`"},
	{"`x-${TF.BigInt}`", "`x-${bigint}`"},
	{"`x-${FormatBrand<'own', {limit: 5}> & string}`", "`x-${string}`"},
	{"`x-${bigint & Brand}`", "`x-${bigint}`"},
	{"`x-${boolean & Brand}`", "'x-true' | 'x-false'"},
	{"`x-${'foo' & Brand}`", "'x-foo'"},
	{"`x-${5 & Brand}`", "'x-5'"},
	{"`x-${5n & Brand}`", "'x-5'"},
	{"`x-${Colour}`", "'x-red' | 'x-blue'"},
	{"`${Colour}-${Count}`", "`red-${number}` | `blue-${number}`"},
	{"`x-${Num}`", "'x-0' | 'x-1'"},
	{"`x-${Num & Brand}`", "'x-0' | 'x-1'"},
	{"`x-${Word & Brand}`", "'x-a' | 'x-b'"},
	{"`x-${Id}` & Brand", "`x-id-${string}` & Brand"},
	{"`x-${Count}` & Brand", "`x-${number}` & Brand"},
	{"`x-${5 & Brand}` & Brand", "'x-5' & Brand"},
	{"Uppercase<string> & `x-${Id}`", "`x-id-${string}`"},
	{"Partial<Id> & Other", "Id & Other"},
	{"Uppercase<Id>", "`ID-${string}`"},
	{"Uppercase<'foo' & Brand>", "'FOO'"},
	{"`x-${Uppercase<Id>}`", "`x-ID-${string}`"},

	{"Partial<Id>", "Id"},
	{"Required<Id>", "Id"},
	{"Readonly<Id>", "Id"},
	{"Mine<Id>", "Id"},
	{"Alias<Id>", "Id"},
	{"Nested<Id>", "Id"},
	{"NoBrand<Id>", "Id"},
	{"Partial<string & Brand>", "string & Brand"},
	{"Partial<Uppercase<string> & Brand>", "string & Brand"},
	{"Partial<Two>", "string"},
	{"Partial<Count>", "Count"},
	{"Partial<bigint & Brand>", "bigint & Brand"},
	{"Partial<boolean & Brand>", "boolean & Brand"},
	{"Partial<Colour>", "Colour"},
	{"Partial<TF.Email>", "TF.Email"},
	{"Partial<TF.Int8>", "TF.Int8"},
	{"Partial<Id | null>", "Id | null"},
	{"Partial<Id | Date>", "Id | Partial<Date>"},
	{"Partial<Id | {a: string}>", "Id | {a?: string}"},
	{"Alias<Id | {a: string}>", "Id | {a?: string}"},
	{"DeepPartial<{id: Id; n: Count}>", "{id?: Id; n?: Count}"},
	{"`x-${Id}` | Partial<Id>", "`x-id-${string}` | Id"},
	// The source fits these maps; over plain `string` TypeScript gives `string` too.
	{"OrNull<string>", "string"},
	{"OrNull<Id>", "Id"},
	{"Loose<string>", "string"},
	{"Tag<string>", "string"},
	{"Tag<Id>", "Id"},
	{"Loose<Id>", "Id"},

	{"{id?: Partial<Id>}", "{id?: Id}"},
	{"{id?: `x-${Id}`}", "{id?: `x-id-${string}`}"},
	{"[Partial<Id>, Uppercase<string>?]", "[Id, string?]"},
	{"[`x-${Id}`, ...Two[]]", "[`x-id-${string}`, ...string[]]"},
	{"(id: Partial<Id>, code: Uppercase<string>) => `x-${Id}`", "(id: Id, code: string) => `x-id-${string}`"},
	{"Map<Partial<Id>, Uppercase<string>>", "Map<Id, string>"},
	{"Map<`x-${Id}`, Two>", "Map<`x-id-${string}`, string>"},
	{"Record<Uppercase<string>, number>", "Record<string, number>"},
	{"Record<Two, number>", "Record<string, number>"},
	{"Record<Uppercase<string> & Brand, number>", "Record<string & Brand, number>"},
	{"Record<`x-${Id}`, number>", "Record<`x-id-${string}`, number>"},
	{"[Uppercase<string>] & [TF.String<{minLength: 1}>]", "[string] & [TF.String<{minLength: 1}>]"},
	{"[Partial<Two>] & [string]", "[string]"},
	{"Partial<Id>[] & [Id]", "Id[] & [Id]"},
	// No key rule is a single text: a key of branded literals alone stays open.
	{"Record<`x-${'red' & Brand}`, number>", "Record<`x-${string}`, number>"},
	{"Record<`x-${'red' & Brand}` & Brand, number>", "Record<`x-${string}` & Brand, number>"},
	{"Record<`x-${'red' & Brand}` & TF.String<{maxLength: 5}>, number>", "Record<`x-${string}` & TF.String<{maxLength: 5}>, number>"},
	{"Record<`x-${Id}` & TF.String<{maxLength: 7}>, number>", "Record<`x-id-${string}` & TF.String<{maxLength: 7}>, number>"},
	{"Record<Uppercase<string> & TF.String<{maxLength: 2}>, number>", "Record<string & TF.String<{maxLength: 2}>, number>"},
	{"Record<`x-${'red' & Brand}-${Id}`, number>", "Record<`x-red-id-${string}`, number>"},
}

func scanRows(t *testing.T, typeTexts []string, asValue bool) protocol.Response {
	t.Helper()
	var source strings.Builder
	source.WriteString(optionsHeader + textTypesHeader)
	for index, typeText := range typeTexts {
		if asValue {
			fmt.Fprintf(&source, "declare const value%d: %s;\ngetRunTypeId(value%d);\n", index, typeText, index)
		} else {
			source.WriteString("getRunTypeId<" + typeText + ">();\n")
		}
	}
	session := setupInline(t, map[string]string{"a.ts": source.String()})
	response := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"a.ts"}, IncludeRunTypes: true})
	if response.Error != "" || len(response.Diagnostics) > 0 || len(response.Sites) != len(typeTexts) {
		t.Fatalf("want %d sites and no message, got %d, %q and %v", len(typeTexts), len(response.Sites), response.Error, response.Diagnostics)
	}
	return response
}

func TestTextTypes_ReadAsTheirTwin(t *testing.T) {
	var typeTexts, twins []string
	for _, row := range textTwins {
		typeTexts, twins = append(typeTexts, row.typeText), append(twins, row.twin)
	}
	static, staticTwin := scanRows(t, typeTexts, false), scanRows(t, twins, false)
	value, valueTwin := scanRows(t, typeTexts, true), scanRows(t, twins, true)
	for index, row := range textTwins {
		want := staticTwin.Sites[index].ID
		for shape, got := range map[string]string{
			"static": static.Sites[index].ID, "value": value.Sites[index].ID, "value of the twin": valueTwin.Sites[index].ID,
		} {
			if got != want {
				t.Errorf("%s (%s): id %s, want the %s of %s", row.typeText, shape, got, want, row.twin)
			}
		}
	}
	// Each side was scanned alone, so no node comes from the other.
	twinNodes := map[string]string{}
	for _, node := range staticTwin.RunTypes {
		twinNodes[node.ID] = nodeUnnamed(t, node)
	}
	for _, node := range static.RunTypes {
		// A union keeps the written order of its members, which is no part of its id.
		if want := twinNodes[node.ID]; want != "" && node.Kind != reflection.KindUnion && nodeUnnamed(t, node) != want {
			t.Errorf("node %s:\n%s\nits twin:\n%s", node.ID, nodeUnnamed(t, node), want)
		}
	}
}

func nodeUnnamed(t *testing.T, node *reflection.RunType) string {
	t.Helper()
	unnamed := *node
	unnamed.TypeName, unnamed.TypeArguments = "", nil
	return responseJSON(t, protocol.Response{RunTypes: []*reflection.RunType{&unnamed}})
}

// typesThatStayObjects change the values, or have a source TypeScript does not keep.
var typesThatStayObjects = []string{"Flags<Id>", "Pick<Id, never>", "Partial<Date>", "{[K in keyof Id]: 1}"}

func TestTextTypes_MappedTypesThatStayObjects_Static(t *testing.T) {
	for _, typeText := range typesThatStayObjects {
		_, node := resolveInline(t, optionsHeader+textTypesHeader+"getRunTypeId<"+typeText+">();\n")
		if node.Kind != reflection.KindObjectLiteral {
			t.Errorf("%s: kind %d, want an object", typeText, node.Kind)
		}
	}
}

func TestTextTypes_MappedTypesThatStayObjects_Reflect(t *testing.T) {
	for _, typeText := range typesThatStayObjects {
		_, node := resolveInline(t, optionsHeader+textTypesHeader+"declare const value: "+typeText+";\ngetRunTypeId(value);\n")
		if node.Kind != reflection.KindObjectLiteral {
			t.Errorf("%s: kind %d, want an object", typeText, node.Kind)
		}
	}
}

// Reading makes new types in the checker: unrelated types, even spelled like a made one, keep ids, member order and nodes.
func TestTextTypes_ReadingOrderChangesNothing(t *testing.T) {
	unrelated := optionsHeader + "export {};\nenum Num {A, B}\n"
	for _, typeText := range []string{
		"`x-id-${string}` | `x-${number}` | 'x-foo' | 'x-red' | 'x-blue' | Date",
		"'x-blue' | 'x-red' | {a: string} | {b: number}",
		"`x-${number}` | `x-${bigint}` | `x-id-${string}` | Num | null",
		"string | {a: `x-id-${string}`} | {a: `x-${number}`}",
		"{u: 'x-true' | 'x-false' | 'x-5' | 'x-foo'; m: Map<`x-id-${string}`, `x-${string}` | 7>}",
	} {
		unrelated += "getRunTypeId<" + typeText + ">();\n"
	}
	reading := optionsHeader + "export {};\n" + textTypesHeader
	for _, row := range textTwins {
		reading += "getRunTypeId<" + row.typeText + ">();\n"
	}
	results := map[string]string{}
	for _, order := range [][]string{{"unrelated.ts", "reading.ts"}, {"reading.ts", "unrelated.ts"}} {
		session := setupInline(t, map[string]string{"unrelated.ts": unrelated, "reading.ts": reading})
		first := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: order[:1], IncludeRunTypes: true})
		second := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: order[1:], IncludeRunTypes: true})
		response := first
		if order[1] == "unrelated.ts" {
			response = second
		}
		if first.Error != "" || second.Error != "" || len(response.Sites) != 5 {
			t.Fatalf("scan failed: %q %q, %d sites", first.Error, second.Error, len(response.Sites))
		}
		results[order[0]] = printedCalls(t, session, "unrelated.ts") + responseJSON(t, protocol.Response{Sites: response.Sites, RunTypes: response.RunTypes})
	}
	if results["unrelated.ts"] != results["reading.ts"] {
		t.Errorf("unrelated types read first:\n%s\nread last:\n%s", results["unrelated.ts"], results["reading.ts"])
	}
}

// printedCalls is TypeScript's own text of the type argument of every call of the file.
func printedCalls(t *testing.T, session *resolver.Session, name string) string {
	t.Helper()
	sourceFile := session.Program.SourceFile(tspath.ResolvePath(session.Program.TS.GetCurrentDirectory(), name))
	var printed strings.Builder
	for _, statement := range sourceFile.Statements.Nodes {
		if ast.IsExpressionStatement(statement) {
			argument := statement.Expression().TypeArguments()[0]
			printed.WriteString(session.Checker().TypeToString(session.Checker().GetTypeFromTypeNode(argument)) + "\n")
		}
	}
	return printed.String()
}
