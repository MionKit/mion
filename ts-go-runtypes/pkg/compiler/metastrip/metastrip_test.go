package metastrip_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

const header = "import * as TF from '@mionjs/run-types/formats';\nimport * as TFT from '@mionjs/run-types/formats/temporal';\n"

// assertStrip strips `header + source` and compares the body with want.
func assertStrip(t *testing.T, source, want string) {
	t.Helper()
	got := strings.TrimPrefix(strip(t, header+source), header)
	if got != want {
		t.Errorf("strip of\n  %s\ngot\n  %s\nwant\n  %s", source, got, want)
	}
}

// familyRows spell one use of every format family; a builtin class base prints by its global name.
var familyRows = map[string][2]string{
	"stringFormat":           {"TF.String<{maxLength: 9}>", "string"},
	"numberFormat":           {"TF.Number<{min: 1}>", "number"},
	"bigintFormat":           {"TF.BigInt<{min: 1n}>", "bigint"},
	"email":                  {"TF.Email", "string"},
	"ip":                     {"TF.IP", "string"},
	"creditCard":             {"TF.CreditCard", "string"},
	"domain":                 {"TF.Domain", "string"},
	"url":                    {"TF.StringUrl", "string"},
	"date":                   {"TF.StringDate", "string"},
	"time":                   {"TF.StringTime", "string"},
	"dateTime":               {"TF.StringDateTime", "string"},
	"nativeDate":             {"TF.Date<{min: '2020-01-01'}>", "Date"},
	"nativeUrl":              {"TF.Url", "URL"},
	"temporalInstant":        {"TFT.Instant", "Temporal.Instant"},
	"temporalZonedDateTime":  {"TFT.ZonedDateTime", "Temporal.ZonedDateTime"},
	"temporalPlainDate":      {"TFT.PlainDate", "Temporal.PlainDate"},
	"temporalPlainTime":      {"TFT.PlainTime", "Temporal.PlainTime"},
	"temporalPlainDateTime":  {"TFT.PlainDateTime", "Temporal.PlainDateTime"},
	"temporalPlainYearMonth": {"TFT.PlainYearMonth", "Temporal.PlainYearMonth"},
}

func TestStrip_EveryFormatFamilyHasARow(t *testing.T) {
	for family := range schemadoc.FormatFamilies {
		if _, ok := familyRows[family]; !ok {
			t.Errorf("format family %q has no row in familyRows: say what a use of it strips to", family)
		}
	}
	for family, row := range familyRows {
		if _, ok := schemadoc.FormatFamilies[family]; !ok {
			t.Errorf("familyRows lists %q, which is no format family", family)
			continue
		}
		assertStrip(t, "export type A = "+row[0]+";\n", "export type A = "+row[1]+";\n")
	}
}

func TestStrip_CollectionAndStructuralFormats(t *testing.T) {
	rows := [][2]string{
		{"TF.FormattedArray<string[], {minItems: 1}>", "string[]"},
		{"TF.FormattedArray<TF.Email[], {uniqueItems: true}>", "string[]"},
		{"TF.FormattedSet<Set<TF.Lowercase>, {maxItems: 3}>", "Set<string>"},
		{"TF.FormattedMap<Map<string, TF.Email>, {minItems: 1}>", "Map<string, string>"},
		{"TF.FormattedArray<number[], {contains: 1}>", "number[]"},
		{"TF.FormattedObject<{a: TF.Email}, {minProperties: 1}>", "{a: string}"},
		{"TF.UUID", "string"},
	}
	for _, row := range rows {
		assertStrip(t, "export type A = "+row[0]+";\n", "export type A = "+row[1]+";\n")
	}
}

// The resolver agreement test reads the same rows, so the text it checks is what the strip writes.
func TestStrip_SharedMetadataRows(t *testing.T) {
	for _, row := range testfixtures.MetadataStripRows {
		assertStrip(t, "export type A = "+row.Type+";\n", "export type A = "+row.Stripped+";\n")
	}
}

// A mapped type flattens a branded object into one object of data + sentinels: it stays, the brand-only member drops.
func TestStrip_KeepsAFlattenedBrandedObject(t *testing.T) {
	rows := [][2]string{
		{"Readonly<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Readonly<{id: string}>"},
		{"Partial<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Partial<{id: string}>"},
	}
	for _, row := range rows {
		assertStrip(t, "export type A = "+row[0]+";\n", "export type A = "+row[1]+";\n")
	}
}

func TestStrip_NominalBrandAndUserMetadata(t *testing.T) {
	rows := [][2]string{
		{"TF.String<{maxLength: 9}, 'UserId'>", "string"},
		{"number & {unit?: ['kg']}", "number"},
		{"{unit?: ['kg']} & number", "number"},
		{"('a' | 'b') & {x?: 1}", "('a' | 'b')"},
		{"(string & {__tag?: 1})[]", "(string)[]"},
		{"TF.Email & {note?: 'x'}", "string"},
		{"Date & {unit?: ['kg']}", "Date"},
		{"string[] & {x?: 1}", "string[]"},
		{"TF.Email | null", "string | null"},
	}
	for _, row := range rows {
		assertStrip(t, "export type A = "+row[0]+";\n", "export type A = "+row[1]+";\n")
	}
}

func TestStrip_ProjectAliasesStayReferences(t *testing.T) {
	assertStrip(t,
		"type UserId = TF.String<{maxLength: 9}, 'UserId'>;\nconst id: UserId = 'a';\ntype Ids = UserId[];\n",
		"type UserId = string;\nconst id: UserId = 'a';\ntype Ids = UserId[];\n")
	assertStrip(t,
		"type Bounded<P extends {maxLength: number}> = TF.String<P>;\nconst name: Bounded<{maxLength: 3}> = 'a';\n",
		"type Bounded<P extends {maxLength: number}> = string;\nconst name: Bounded<{maxLength: 3}> = 'a';\n")
	assertStrip(t, "type A = B;\ntype B = TF.Email;\nconst a: A = 'x';\n", "type A = B;\ntype B = string;\nconst a: A = 'x';\n")
}

func TestStrip_LeavesGenericDefinitionsObjectMergesValuesAndImports(t *testing.T) {
	kept := []string{
		"type Tagged<T> = T & {__tag?: 1};\n",
		"type Both = {a: string} & {b: number};\nconst both: Both = {a: '', b: 1};\n",
		"const email = TF.email();\nconst text = 'TF.Email';\n",
		"import type {Email} from '@mionjs/run-types/formats';\nexport type {Email};\n",
		"type F<B extends readonly unknown[], P> = TF.FormattedArray<B, {minItems: 1}>;\n",
	}
	for _, source := range kept {
		assertStrip(t, source, source)
	}
	// A use of a generic alias whose base is a type parameter is stripped at the use.
	assertStrip(t, "type Tagged<T> = T & {__tag?: 1};\nconst a: Tagged<string> = 'a';\n",
		"type Tagged<T> = T & {__tag?: 1};\nconst a: string = 'a';\n")
}

func TestStrip_EveryTypePosition(t *testing.T) {
	source := `interface User { email: TF.Email; tags?: TF.Email[] }
type Lit = { email: TF.Email };
class Account {
  email: TF.Email = '';
  constructor(public owner: TF.Email, readonly id: TF.UUID) {}
  read(): TF.Email { return this.email; }
}
function send(to: TF.Email, cc: Array<TF.Email>): TF.Email { return to; }
const arrow = (to: TF.Email): TF.Email[] => [to];
declare function pick<T extends TF.Email>(value: T): T;
const cast = 'a' as TF.Email;
const checked = 'a' satisfies TF.Email;
const list = new Array<TF.Email>();
type Fn = (email: TF.Email) => TF.Lowercase;
type Cond<T> = T extends TF.Email ? 1 : 0;
type Mapped = { [K in 'a']: TF.Email };
type Tuple = [TF.Email, TF.Number<{min: 1}>];
type Ind = User['email'];
`
	want := `interface User { email: string; tags?: string[] }
type Lit = { email: string };
class Account {
  email: string = '';
  constructor(public owner: string, readonly id: string) {}
  read(): string { return this.email; }
}
function send(to: string, cc: Array<string>): string { return to; }
const arrow = (to: string): string[] => [to];
declare function pick<T extends string>(value: T): T;
const cast = 'a' as string;
const checked = 'a' satisfies string;
const list = new Array<string>();
type Fn = (email: string) => string;
type Cond<T> = T extends string ? 1 : 0;
type Mapped = { [K in 'a']: string };
type Tuple = [string, number];
type Ind = User['email'];
`
	assertStrip(t, source, want)
}

func TestStrip_TypeofReadsAPackageValueOnly(t *testing.T) {
	assertStrip(t, "const own = 'a' as TF.Email;\ntype Own = typeof own;\n", "const own = 'a' as string;\ntype Own = typeof own;\n")
	got := stripSources(t, map[string]string{
		"main.ts":                       "import {shared} from 'pkg';\ntype Shared = typeof shared;\n",
		"node_modules/pkg/package.json": `{"name": "pkg", "types": "index.d.ts"}`,
		"node_modules/pkg/index.d.ts":   "import * as TF from '@mionjs/run-types/formats';\nexport declare const shared: TF.Email;\n",
	})
	if want := "import {shared} from 'pkg';\ntype Shared = string;\n"; got != want {
		t.Errorf("typeof a package value:\ngot  %q\nwant %q", got, want)
	}
}

func TestStrip_IndexedAccessReadsAPackageTypeOnly(t *testing.T) {
	assertStrip(t, "type U = {a: TF.Email};\ntype A = U['a'];\n", "type U = {a: string};\ntype A = U['a'];\n")
	got := stripSources(t, map[string]string{
		"main.ts":                       "import type {LibUser} from 'pkg';\nconst email: LibUser['email'] = 'a';\n",
		"node_modules/pkg/package.json": `{"name": "pkg", "types": "index.d.ts"}`,
		"node_modules/pkg/index.d.ts":   "import * as TF from '@mionjs/run-types/formats';\nexport interface LibUser {email: TF.Email}\n",
	})
	if want := "import type {LibUser} from 'pkg';\nconst email: string = 'a';\n"; got != want {
		t.Errorf("an indexed access on a package type:\ngot  %q\nwant %q", got, want)
	}
}

func TestStrip_LeavesAPackageAliasWithAnUnwrittenCollectionBase(t *testing.T) {
	sources := map[string]string{
		"main.ts":                       "import type {Tags} from 'pkg';\nconst tags: Tags = [];\n",
		"node_modules/pkg/package.json": `{"name": "pkg", "types": "index.d.ts"}`,
		"node_modules/pkg/index.d.ts":   "import * as TF from '@mionjs/run-types/formats';\nexport type Tags = TF.FormattedArray<string[], {minItems: 1}>;\n",
	}
	if got := stripSources(t, sources); got != sources["main.ts"] {
		t.Errorf("a package alias whose base is not written here stays:\ngot %q", got)
	}
}

// {x?} is metadata on the string arm but a property on the object arm: unknown metadata, so the node stays as written.
func TestStrip_LeavesMixedArmsAsWritten(t *testing.T) {
	for _, source := range []string{
		"type V = (string | {a: number}) & {x?: number};\n",
		// A user tag of the marker's shape is user metadata, not a marker brand.
		"type Batch<R> = (string | Readonly<Record<string, string>>) & {readonly __batchTag?: R};\ntype B = Batch<1>;\n",
	} {
		if got := stripSources(t, map[string]string{"main.ts": source}); got != source {
			t.Errorf("mixed arms changed:\ngot  %q\nwant %q", got, source)
		}
	}
	// Metadata on every arm still strips.
	assertStrip(t, "type V = (string | number) & {x?: number};\n", "type V = (string | number);\n")
}

// Run-types' marker brands are mion's own TS-only tags: lifted on every arm, object arms included.
func TestStrip_LiftsMarkerBrandsOnEveryArm(t *testing.T) {
	assertStrip(t,
		"type InjectBatchId<Routes> = (string | Readonly<Record<string, string>>) & {\n  readonly __rtInjectBatchIdBrand?: Routes;\n};\ntype B = InjectBatchId<1>;\n",
		"type InjectBatchId<Routes> = (string | Readonly<Record<string, string>>);\ntype B = InjectBatchId<1>;\n")
	// With no primitive arm the brand is not metadata anywhere: an object marker stays as written.
	source := "interface Entry {id: string}\ntype InjectRunTypeId<T> = Entry & {readonly __rtInjectRunTypeIdBrand?: T};\ntype I = InjectRunTypeId<1>;\n"
	if got := stripSources(t, map[string]string{"main.ts": source}); got != source {
		t.Errorf("an object marker changed:\ngot %q", got)
	}
}

// A union arm over a type parameter is a generic definition: it stays as written, its uses strip.
func TestStrip_LeavesAGenericUnionArmAsWritten(t *testing.T) {
	kept := []string{
		"type PureFunction<F> = (F | {id: string}) & {readonly __rtPureFunctionBrand?: never};\n",
		"type Tagged<T> = (T | {a: number}) & {x?: number};\n",
	}
	for _, source := range kept {
		assertStrip(t, source, source)
	}
}

// A primitive beside an object extended with `&` is not metadata: the object is its own union arm.
func TestStrip_LeavesAnObjectExtensionBesideAPrimitive(t *testing.T) {
	kept := []string{
		"type V = string | ({a: number} & {x?: number});\nconst v: V = {a: 1, x: 2};\n",
		"type Ext = {a: number} & {x?: number};\ntype V = string | Ext;\nconst v: V = {a: 1, x: 2};\n",
		"type V = ({a: number} | {b: string}) & {x?: number};\nconst v: V = {a: 1, x: 2};\n",
	}
	for _, source := range kept {
		assertStrip(t, source, source)
	}
	assertStrip(t, "type V = TF.Email | ({a: number} & {x?: number});\n", "type V = string | ({a: number} & {x?: number});\n")
}

// Argument nodes spelled out of source order are written as one edit; a multi-line one leaves the node as written.
func TestStrip_ArgumentsOutOfOrder(t *testing.T) {
	pkg := map[string]string{
		"node_modules/pkg/package.json": `{"name": "pkg", "types": "index.d.ts"}`,
		"node_modules/pkg/index.d.ts":   "export type Either<A, B> = (A & {x?: 1}) | (B & {y?: 1});\n",
	}
	rows := [][2]string{
		{"import type {Either} from 'pkg';\nconst e: Either<number, string> = 1;\n", "import type {Either} from 'pkg';\nconst e: (string | number) = 1;\n"},
		{"import type {Either} from 'pkg';\nconst e: Either<number, {\n  a: 1;\n}> = 1;\n", ""},
	}
	for _, row := range rows {
		sources := map[string]string{"main.ts": row[0]}
		for name, text := range pkg {
			sources[name] = text
		}
		want := row[1]
		if want == "" {
			want = row[0]
		}
		if got := stripSources(t, sources); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

// A kept base spanning lines stays in place: the rewrite refuses a multi-line edit.
func TestStrip_KeepsAMultiLineBaseInPlace(t *testing.T) {
	assertStrip(t, "export type A = TF.FormattedObject<{\n  a: TF.Email;\n  b: number;\n}, {minProperties: 1}>;\n",
		"export type A = {\n  a: string;\n  b: number;\n};\n")
	assertStrip(t, "export type B = {unit?: ['kg']} &\n  number;\n", "export type B = number;\n")
	assertStrip(t, "export type C = {\n  a: 1;\n} & {\n  b: TF.Email;\n};\n", "export type C = {\n  a: 1;\n} & {\n  b: string;\n};\n")
}
