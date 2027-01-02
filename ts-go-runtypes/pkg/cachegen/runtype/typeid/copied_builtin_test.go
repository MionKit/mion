package typeid_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

const copiedHeader = `import {getRunTypeId} from '@mionjs/run-types';
type Mutable<T> = {-readonly [K in keyof T]: T[K]};
type Deep<T> = {readonly [K in keyof T]: Deep<T[K]>};
type DeepCond<T> = T extends (...args: never[]) => unknown ? T : T extends object ? {readonly [K in keyof T]: DeepCond<T[K]>} : T;
type DeepPartial<T> = {[K in keyof T]?: DeepPartial<T[K]>};
type Brand = {readonly __brand: 'x'};
type Flags<T> = {[K in keyof T]: boolean};
type List = string[] & Brand;
interface Day extends Date {readonly __brand: 'Day'}
declare class Row {when: Date; private secret: string}
declare class Hidden extends Date {#secret: string; private own: string}
declare class Hosted extends Date {owner: Row | Day}
declare class Failure extends Error {code: number}
namespace Own {
  export interface Date {getTime: string}
  export type Readonly<T> = {[K in keyof T]: string};
}
`

// wholeCopies keep every member, so each is the type they copy.
var wholeCopies = []string{
	"Readonly<X>", "Readonly<Readonly<X>>", "Mutable<X>", "Mutable<Readonly<X>>", "Required<X>",
	"Deep<X>", "Readonly<Deep<Deep<X>>>", "DeepCond<X>", "Pick<X, keyof X>", "{readonly [K in keyof X]: X[K]}",
}

var partialCopies = []string{"Partial<X>", "Readonly<Partial<X>>", "DeepPartial<X>"}

// dataBuiltins has a row for each built-in mion reads as data; a list needs a brand, as TypeScript keeps a plain one.
func dataBuiltins(t *testing.T) []string {
	rows := map[string]string{
		"Date": "Date", "Map": "Map<string, Date>", "ReadonlyMap": "ReadonlyMap<string, {a: number}>", "Set": "Set<Date>",
		"ReadonlySet": "ReadonlySet<Date>", "Array": "string[] & Brand", "ReadonlyArray": "readonly Date[] & Brand", "URL": "URL",
	}
	builtins := []string{"Day", "Date & Brand", "Map<string, Date> & Brand", "[string, Date] & Brand", "Hidden"}
	for _, name := range typeid.PatchableGlobalsForTest() {
		if rows[name] == "" {
			t.Errorf("no row for the built-in %s", name)
		}
		builtins = append(builtins, rows[name])
	}
	temporals := len(builtins)
	for subKind := range 10_000 {
		if info, ok := reflection.TemporalInfoBySubKind(reflection.ReflectionSubKind(subKind)); ok {
			builtins = append(builtins, info.Builtin)
		}
	}
	if len(builtins) == temporals {
		t.Error("no Temporal type found")
	}
	return builtins
}

// droppedBuiltins are no data, on any lib.
func droppedBuiltins() []string {
	builtins := []string{
		"RegExp", "WeakMap<object, string>", "DataView", "Uint8Array", "BigInt64Array<ArrayBuffer>", "Error", "TypeError", "AggregateError",
		"Intl.NumberFormat", "Intl.DateTimeFormatOptions",
	}
	builtins = append(builtins, reflection.BinaryRootGlobals...)
	for _, name := range reflection.PromiseGlobals {
		builtins = append(builtins, name+"<string>")
	}
	return builtins
}

var platformBuiltins = []string{"Headers", "Response", "Request", "RequestInit", "Blob", "File", "URLSearchParams", "MessageEvent", "HTMLElement"}

// copiedIDs is the id of each type, in order.
func copiedIDs(t *testing.T, lib, options, shape string, typeTexts []string, extra map[string]string) []string {
	t.Helper()
	source := copiedHeader
	for _, typeText := range typeTexts {
		source += longIDCallShapes[shape](typeText)
	}
	_, response := scanUnderLibIn(t, tspath.NormalizePath(t.TempDir()), lib, options, source, extra)
	if len(response.Sites) != len(typeTexts) {
		t.Fatalf("want %d sites, got %d and %v", len(typeTexts), len(response.Sites), response.Diagnostics)
	}
	ids := make([]string, len(typeTexts))
	for index, site := range response.Sites {
		ids[index] = site.ID
	}
	return ids
}

// checkCopied compares the two types of each pair, in both call shapes.
func checkCopied(t *testing.T, lib, options string, pairs [][2]string, isSame bool, extra map[string]string) {
	t.Helper()
	var typeTexts []string
	for _, pair := range pairs {
		typeTexts = append(typeTexts, pair[0], pair[1])
	}
	static := copiedIDs(t, lib, options, "static", typeTexts, extra)
	if !slices.Equal(static, copiedIDs(t, lib, options, "reflection", typeTexts, extra)) {
		t.Errorf("the two call shapes differ on %v", typeTexts)
	}
	for index, pair := range pairs {
		if got := static[2*index] == static[2*index+1]; got != isSame {
			t.Errorf("%s and %s: same id = %v, want %v", pair[0], pair[1], got, isSame)
		}
	}
}

func copyPairs(builtins []string, copies ...[]string) (pairs [][2]string) {
	for _, builtin := range builtins {
		for _, copied := range slices.Concat(copies...) {
			pairs = append(pairs, [2]string{strings.ReplaceAll(copied, "X", "("+builtin+")"), builtin})
		}
	}
	return pairs
}

func TestCopiedBuiltin_IsTheBuiltin(t *testing.T) {
	checkCopied(t, "esnext,dom", "", append(copyPairs(dataBuiltins(t), wholeCopies),
		[2]string{"Required<Partial<Date>>", "Date"}, [2]string{"{[K in keyof URL]: Required<Partial<URL[K]>>}", "URL"}), true, nil)
}

func TestCopiedBuiltin_NoDataStaysNoData(t *testing.T) {
	checkCopied(t, "esnext,dom", "", copyPairs(append(droppedBuiltins(), platformBuiltins...), wholeCopies, partialCopies), true, nil)
	checkCopied(t, "esnext", runtimeTypes, copyPairs([]string{"Headers", "RuntimeHandle", "NodeJS.Timeout", "URL"}, wholeCopies), true, testfixtures.RuntimePackages())
	checkCopied(t, "esnext", runtimeTypes, [][2]string{{"[Readonly<Headers>] & [Headers]", "[Headers]"}, {"{h: Partial<Headers>[]}", "{h: Headers[]}"}}, true, testfixtures.RuntimePackages())
}

// An interface with no runtime value is the project's once it adds members.
func TestCopiedBuiltin_FollowsAFilledInterface(t *testing.T) {
	checkCopied(t, "esnext", runtimeTypes, [][2]string{{"Readonly<NodeJS.Env>", "NodeJS.Env"}}, true, envUnfilled.extra)
	checkCopied(t, "esnext", runtimeTypes, [][2]string{{"Readonly<NodeJS.Env>", "{readonly PORT: string; readonly TZ?: string; readonly [key: string]: string | undefined}"}}, true, envFilled.extra)
}

func TestCopiedBuiltin_AtEveryPosition(t *testing.T) {
	var pairs [][2]string
	for _, position := range []string{
		"{d: X}", "{d?: X}", "X[]", "[X, X?]", "Record<string, X>", "X | string", "Map<string, X>", "Set<X>", "() => X", "X & Brand", "X & {a: 1n}",
	} {
		for _, builtin := range []string{"Date", "Map<string, Date>", "Temporal.Instant", "RegExp"} {
			pairs = append(pairs, [2]string{strings.ReplaceAll(position, "X", "Readonly<"+builtin+">"), strings.ReplaceAll(position, "X", builtin)})
		}
	}
	checkCopied(t, "esnext,dom", "", append(pairs,
		[2]string{"Deep<{d: Date; list: Date[]; o?: {url: URL}}>", "{readonly d: Date; readonly list: readonly Date[]; readonly o?: {readonly url: URL}}"},
		// TypeScript maps a method to an object without members, whatever the mapped type makes of them.
		[2]string{"{[K in keyof Date]: Flags<Date[K]>}", "Date"},
		[2]string{"DeepCond<{d: Date; o?: {url: URL}}>", "{readonly d: Date; readonly o?: {readonly url: URL}}"},
	), true, nil)
}

// Anything lost, added or changed gives no built-in, whatever the type is called.
func TestCopiedBuiltin_ChangedMembersStayAnObject(t *testing.T) {
	var pairs [][2]string
	for builtin, changes := range map[string][]string{
		"Date": {
			"Own.Readonly<Date>", "Own.Date", "Readonly<Own.Date>", "Pick<Date, 'getTime'>", "Omit<Date, 'getTime'>", "{[K in keyof Date]: Date[K] | null}",
			"{[K in keyof Date]: Date[K] | undefined}", "{[K in keyof Date]: K extends 'getTime' ? () => string : Date[K]}",
			"{[K in keyof Date | 'x']: K extends keyof Date ? Date[K] : 1}", "{[K in keyof Date as K | `x-${string}`]: Date[K]}",
			"{[K in keyof Date as K extends 'getTime' ? 'time' : K]: Date[K]}", "{[K in keyof Date as Exclude<K, 'getTime'>]: Date[K]}",
		},
		"URL": {
			"{[K in keyof URL]: URL[K] extends URLSearchParams ? {[P in keyof URL[K]]: 1} : URL[K]}", "{[K in keyof URL]: URL[K] extends string ? 1 : URL[K]}",
		},
		"string[] & Brand":        {"{[K in keyof List]: K extends number ? List[K] | undefined : List[K]}"},
		"Map<string, Date>":       {"{[K in keyof Map<string, Date>]: boolean}", "Readonly<Map<string, 1>>"},
		"Uint8Array":              {"{[K in keyof Uint8Array]: 1}"},
		"GeolocationPosition":     {"{[K in keyof GeolocationPosition]: K extends 'coords' ? Pick<GeolocationCoordinates, 'latitude'> : GeolocationPosition[K]}"},
		"Hosted":                  {"{[K in keyof Hosted]: K extends 'owner' ? Row | Readonly<Row> : Hosted[K]}"},
		"Error":                   {"Pick<Error, 'name' | 'message'>", "{[K in keyof Error]: 1}", "Readonly<Failure>"},
		"Row":                     {"Readonly<Row>"},
		"{readonly when: string}": {"Readonly<{when: Date}>"},
	} {
		for _, changed := range changes {
			pairs = append(pairs, [2]string{changed, builtin})
		}
	}
	checkCopied(t, "esnext,dom", "", pairs, false, nil)
}

// A member that gives the built-in back must not make the comparison endless.
func TestCopiedBuiltin_ThatHoldsItselfEnds(t *testing.T) {
	merged := globals("interface Date {next: Date; map?: Map<string, Date>}\ninterface Map<K, V> {owner: Map<K, V> | null}\n")
	checkCopied(t, "esnext,dom", "", copyPairs([]string{"Date", "Map<string, Date>"}, wholeCopies), true, merged)
	checkCopied(t, "esnext,dom", "", [][2]string{{"{[K in keyof Date]: K extends 'next' ? Pick<Date, 'next'> : Date[K]}", "Date"}}, false, merged)
}

// Reading a layer twice would double the time with each: this chain would not end.
func TestCopiedBuiltin_LongChainEnds(t *testing.T) {
	chain := "{last: Date}"
	for range 40 {
		chain = "Omit<" + chain + ", 'x'>"
	}
	checkCopied(t, "esnext,dom", "", [][2]string{{"Readonly<" + chain + ">", "{readonly last: Date}"}}, true, nil)
}

func TestCopiedBuiltin_ScanOrderChangesNothing(t *testing.T) {
	typeTexts := []string{"Date", "Readonly<Date>", "Deep<URL>", "URL", "Partial<Error>", "Error", "Partial<Date>", "{d: Deep<Date>}", "{d: Date}", "{[K in keyof Date]: boolean}", "Mutable<Map<string, Date>>"}
	reversed := slices.Clone(typeTexts)
	slices.Reverse(reversed)
	for shape := range longIDCallShapes {
		ids := copiedIDs(t, "esnext,dom", "", shape, reversed, nil)
		slices.Reverse(ids)
		if want := copiedIDs(t, "esnext,dom", "", shape, typeTexts, nil); !slices.Equal(ids, want) {
			t.Errorf("%s: the ids follow the scan order: %v and %v", shape, want, ids)
		}
	}
}
