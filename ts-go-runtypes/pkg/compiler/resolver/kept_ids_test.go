package resolver_test

import (
	"fmt"
	"strings"
	"testing"
)

const keptIDsHeader = `declare const tag: unique symbol;
interface User {a: string; b: number}
interface Tree {kids: TF.FormattedArray<Tree[], {contains: Tree}>}
interface EmptyBagTree {kids: TF.FormattedArray<EmptyBagTree[], {}>}
enum Num {A, B}
type Flags<T> = {[K in keyof T]: boolean};
type Stringify<T> = {[K in keyof T]: string};
`

// keptIDs were read before the rules on refused options and joins: a type that builds keeps its id.
var keptIDs = []struct{ typeText, builder, id string }{
	{"string[]", "RT.array(TF.string())", "uZsGigj"},
	{"Uint8Array", "", "nPVoXyG"},
	{"DataView", "", "lMZBFS3"},
	{"ArrayBuffer", "", "SVwEFyn"},
	{"TF.FormattedArray<string[], {}>", "RT.array(TF.string(), {})", "uZsGigj"},
	{"TF.FormattedArray<string[], {minItems: 1}>", "RT.array(TF.string(), {minItems: 1})", "OT3h6ja"},
	{"TF.FormattedArray<string[], {minItems?: undefined}>", "", "LsOrE2c"},
	{"TF.FormattedArray<string[], {contains: string}>", "RT.array(TF.string(), {contains: TF.string()})", "HrVhxMo"},
	{"TF.FormattedArray<string[], {contains: string; minContains: 2}>", "RT.array(TF.string(), {contains: TF.string(), minContains: 2})", "oqP7ig4"},
	{"TF.FormattedArray<string[], {contains: string; maxContains: 2; minItems: 1}>", "RT.array(TF.string(), {contains: TF.string(), maxContains: 2, minItems: 1})", "EqS1iUg"},
	{"TF.FormattedArray<string[], {contains: string; minContains: undefined}>", "", "HrVhxMo"},
	{"TF.FormattedArray<string[], {contains: string | undefined}>", "", "YBb44M8"},
	{"TF.FormattedArray<(string | undefined)[], {contains: undefined}>", "", "DB5xHdW"},
	{"TF.FormattedArray<string[], {contains: unknown}>", "", "CzreK8D"},
	{"TF.FormattedArray<string[], {contains?: undefined}>", "", "uZsGigj"},
	{"TF.FormattedArray<string[], {minContains: undefined}>", "", "uZsGigj"},
	{"TF.FormattedArray<readonly string[], {contains: string}>", "", "LQTxl6F"},
	{"TF.FormattedArray<[string, number], {contains: string}>", "", "z1i7UJw"},
	{"TF.FormattedArray<TF.FormattedArray<string[], {contains: 'a'}>, {contains: 'b'}>", "", "A291ZP4"},
	{"TF.FormattedArray<TF.FormattedArray<string[], {minItems: 1}>, {contains: 'b'}>", "", "Jl3EeHH"},
	{"TF.FormattedArray<string[], {minItems: 1}>", "RT.array(TF.string(), {minItems: 1, contains: undefined})", "OT3h6ja"},
	{"Set<string>", "RT.set(TF.string())", "J6JBlY4"},
	{"Set<string>", "RT.set(TF.string(), {contains: undefined})", "J6JBlY4"},
	{"TF.FormattedSet<Set<string>, {}>", "RT.set(TF.string(), {})", "J6JBlY4"},
	{"TF.FormattedSet<Set<string>, {contains: string}>", "RT.set(TF.string(), {contains: TF.string()})", "sbjqJHf"},
	{"TF.FormattedSet<ReadonlySet<string>, {contains: string}>", "", "EOH7Wzt"},
	{"TF.FormattedSet<Set<string>, {contains: string; minItems: 2}>", "RT.set(TF.string(), {contains: TF.string(), minItems: 2})", "DclktTd"},
	{"TF.FormattedMap<Map<string, number>, {contains: [string, number]}>", "RT.map(TF.string(), TF.number(), {contains: RT.tuple({required: [TF.string(), TF.number()]})})", "CJTy7ki"},
	{"TF.FormattedMap<Map<string, number>, {contains: [string, unknown]; maxItems: 3}>", "", "unvTJw8"},
	{"User", "RT.object({a: TF.string(), b: TF.number()})", "REmrGys"},
	{"TF.FormattedObject<User, {}>", "RT.object({a: TF.string(), b: TF.number()}, {})", "REmrGys"},
	{"TF.FormattedObject<User, {minProperties: 1}>", "RT.object({a: TF.string(), b: TF.number()}, {minProperties: 1})", "q2cCsdj"},
	{"TF.FormattedObject<User, {minProperties: 1}>", "RT.object({a: TF.string(), b: TF.number()}, {minProperties: 1, propertyNames: undefined, patternProperties: undefined})", "q2cCsdj"},
	{"TF.FormattedObject<User, {minProperties: 1; propertyNames: undefined; patternProperties: undefined}>", "", "q2cCsdj"},
	{"TF.FormattedObject<User, {patternProperties: {'^a': string}}>", "RT.object({a: TF.string(), b: TF.number()}, {patternProperties: {'^a': TF.string()}})", "bXMzZ0b"},
	{"TF.FormattedObject<User, {propertyNames: TF.String<{maxLength: 3}>}>", "RT.object({a: TF.string(), b: TF.number()}, {propertyNames: TF.string({maxLength: 3})})", "hUDowwD"},
	{"TF.FormattedObject<User, {propertyNames: string; patternProperties: {'^a': string}; closed: ['a', 'b']}>", "", "Mbm3Xny"},
	{"TF.FormattedObject<User, {closed: ['a', 'b']; additionalOwn: ['z']}>", "RT.object({a: TF.string(), b: TF.number()}, {closed: ['a', 'b'], additionalOwn: ['z']})", "cDt1MAh"},
	{"TF.FormattedObject<Record<string, number>, {}>", "RT.record(TF.number(), {})", "PuPxVip"},
	{"TF.FormattedObject<Record<string, number>, {propertyNames: 'a' | 'b'}>", "", "NueP0ry"},
	{"TF.FormattedObject<object, {patternProperties: {'^a': string}}>", "", "RGW3r5h"},
	{"TF.FormattedObject<TF.FormattedObject<User, {minProperties: 1}>, {patternProperties: {'^a': string}}>", "", "blesB32"},
	{"Readonly<TF.FormattedObject<User, {patternProperties: {'^a': string}}>>", "", "lkU4tg8"},
	{"{x: TF.FormattedArray<string[], {contains: string}>; y?: TF.FormattedObject<User, {propertyNames: string}>}", "", "BMbtb5V"},
	{"Tree", "", "mVFFucm"},
	{"EmptyBagTree", "", "APGIg2k"},
	{"string[] & TF.StructuralBrand<'formattedArray', {}>", "", "uZsGigj"},

	{"string & {readonly __brand: 'Id'}", "", "XVgYacF"},
	{"TF.Email & {readonly __brand: 'Id'}", "", "mDHSkG8"},
	{"number & {readonly [tag]: 'x'}", "", "ReaT9JR"},
	{"number & {readonly [tag]: {readonly x: true}}", "", "y1Xkdx6"},
	{"number & {dbIndex: true}", "", "zcrxKVd"},
	{"number & {unit?: ['kg']}", "", "AqdH6oc"},
	{"string & {readonly '~effect/Brand': {readonly Id: 'Id'}}", "", "yyJORof"},
	{"string & Record<string, never>", "", "ZiyA96A"},
	{"string & {}", "", "u8ZeFsr"},
	{"(string & {}) | 'a'", "", "RchWFBX"},
	{"'x' & {readonly __brand: 'Id'}", "", "MuMIitp"},
	{"Num & {readonly __brand: 'Id'}", "", "bitGCfP"},
	{"boolean & {readonly __brand: 'Id'}", "", "CQ2UPkQ"},
	{"bigint & {readonly __brand: 'Id'}", "", "xbJJxbh"},
	{"symbol & {readonly __brand: 'Id'}", "", "LI0xHYK"},
	{"`id-${string}` & {readonly __brand: 'Id'}", "", "ZujyINm"},
	{"`id-${string}` & string", "", "unLpM9i"},

	{"string", "", "wDVit5U"},
	{"'foo'", "", "IL5uyam"},
	{"`id-${string}`", "", "unLpM9i"},
	{"`x-${number}`", "", "RDsCuy5"},
	{"`x-${bigint}`", "", "CeHpM1K"},
	{"`x-${boolean}`", "", "tLlYYBj"},
	{"Uppercase<'foo'>", "", "vMhf2Tx"},
	{"Uppercase<'a' | 'b'>", "", "efeBVax"},
	{"Capitalize<`a${string}`>", "", "ryHlMa0"},
	{"`x-${Uppercase<'foo'>}`", "", "QisSEJ0"},
	{"(`id-${string}` | 'a') & {readonly __brand: 'Id'}", "", "jzX8xES"},
	{"(`id-${string}` & {readonly __brand: 'Id'}) | Date", "", "iJS6oMG"},
	{"Record<`id-${string}` & {readonly __brand: 'Id'}, number>", "", "HFsnkeK"},
	{"Record<string & {readonly __brand: 'Id'}, number>", "", "nOSnh2q"},
	{"Map<`id-${string}` & {readonly __brand: 'Id'}, number>", "", "uvdWchQ"},
	{"Partial<string>", "", "wDVit5U"},
	{"Partial<number>", "", "fgpho2k"},
	{"Partial<User>", "", "c2ciyOD"},
	{"Partial<User> & {readonly __brand: 'Id'}", "", "pwTNTco"},
	{"Readonly<User>", "", "bzGa4HE"},
	{"Partial<User | Date>", "", "QsOOetm"},
	{"Partial<string[]>", "", "mnrNvYV"},
	{"Partial<[string, number]>", "", "E3KqAY2"},
	{"Record<'a' | 'b', number>", "", "aUyL5JW"},
	{"Pick<User, 'a'>", "", "EjGLGPp"},
	{"Omit<User, 'a'>", "", "toQMfNj"},
	{"Pick<`id-${string}` & {readonly __brand: 'Id'}, never>", "", "Fg7HTrX"},
	{"Pick<TF.Email, never>", "", "Fg7HTrX"},
	{"Flags<User>", "", "qoqamvK"},
	{"Flags<`id-${string}` & {readonly __brand: 'Id'}>", "", "l27fmMg"},
	{"Stringify<User>", "", "Dl8SMJf"},
	{"{[K in keyof User]: User[K]}", "", "REmrGys"},
}

func TestKeptIDs_Static(t *testing.T) {
	requireKeptIDs(t, func(index int, typeText, _ string) string { return "getRunTypeId<" + typeText + ">();\n" })
}

func TestKeptIDs_Reflect(t *testing.T) {
	requireKeptIDs(t, func(index int, typeText, _ string) string {
		return fmt.Sprintf("declare const value%d: %s;\ngetRunTypeId(value%d);\n", index, typeText, index)
	})
}

func TestKeptIDs_Builder(t *testing.T) {
	requireKeptIDs(t, func(_ int, _, builder string) string {
		if builder == "" {
			return ""
		}
		return "getRunTypeId(" + builder + ");\n"
	})
}

func requireKeptIDs(t *testing.T, call func(index int, typeText, builder string) string) {
	t.Helper()
	var source strings.Builder
	source.WriteString(keptIDsHeader)
	var asked []int
	for index, row := range keptIDs {
		if text := call(index, row.typeText, row.builder); text != "" {
			source.WriteString(text)
			asked = append(asked, index)
		}
	}
	sites, messages := scanJoin(t, source.String())
	if len(messages) > 0 {
		t.Errorf("these types build, got %q", messages)
	}
	if len(sites) != len(asked) {
		t.Fatalf("want %d sites, got %d", len(asked), len(sites))
	}
	for position, index := range asked {
		if row := keptIDs[index]; sites[position].ID != row.id {
			t.Errorf("%s: id %q, want %q", row.typeText, sites[position].ID, row.id)
		}
	}
}
