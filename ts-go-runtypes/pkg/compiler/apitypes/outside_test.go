package apitypes

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
)

// geoDTS is an outside package the API reaches: one declaration per shape a printed type must keep.
const geoDTS = `export interface Address { street: string; city: string; zip?: string }
export type Point = { lat: number; lng: number };
export interface TreeNode { value: string; children: TreeNode[] }
export interface Page<T> { items: T[]; total: number }
export declare class Money {
    #private;
    private secret;
    amount: number;
    readonly currency: string;
    get rounded(): number;
    add(other: Money): Money;
    map<T>(fn: (value: number) => T): T[];
    static zero(): Money;
}
export declare class Priced extends Money { label: string }
export declare class GeoError extends Error { code: number }
export declare enum Role { Admin = "admin", User = "user" }
export declare const enum Level { Low = 0, High = 1 }
declare const brand: unique symbol;
export type UserId = string & { [brand]: "UserId" };
export interface Meta {
    /** @nonEnumerable */
    cached?: string;
    name: string;
}
export declare const origin: { lat: number; lng: number };
export declare namespace Geo { interface Area { name: string } }
export interface Area { size: number }
export * from './extra.js';
`

// trimWithGeo trims an API whose index.d.ts reaches the geo package, laid out beside the usual stubs.
func trimWithGeo(t *testing.T, index string, extra map[string]string) (*Output, Input) {
	t.Helper()
	return trimFilesWithGeo(t, map[string]string{"index.d.ts": index}, extra)
}

// trimFilesWithGeo is trimWithGeo over several declaration files.
func trimFilesWithGeo(t *testing.T, files map[string]string, extra map[string]string) (*Output, Input) {
	t.Helper()
	project := map[string]string{
		"node_modules/geo/package.json": `{"name": "geo", "types": "index.d.ts"}`,
		"node_modules/geo/index.d.ts":   geoDTS,
		"node_modules/geo/extra.d.ts":   "export type Extra = { note: string };\n",
	}
	for rel, text := range extra {
		project[rel] = text
	}
	output, input, err := tryTrimIn(t, files, "", project)
	if err != nil {
		t.Fatal(err)
	}
	return output, input
}

// assertSelfContained: no peer but the router (and the listed libraries), the package checks alone, ids hold.
func assertSelfContained(t *testing.T, output *Output, input Input, peers ...string) {
	t.Helper()
	want := strings.Join(slices.Sorted(slices.Values(append([]string{"@mionjs/router"}, peers...))), ",")
	if strings.Join(output.Externals, ",") != want {
		t.Errorf("peers %v, want %s; warnings %v", output.Externals, want, output.Warnings)
	}
	for rel, text := range output.Files {
		if strings.Contains(text, "'geo'") || strings.Contains(text, `"geo"`) {
			t.Errorf("%s still imports geo:\n%s", rel, text)
		}
	}
	assertChecks(t, input, output)
	assertIDParity(t, input, output)
}

func TestOutside_InterfacesAliasesAndReExports(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Address, Point, Extra } from 'geo';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(a: Address, p: Point) => Promise<Extra>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], "export type Address = {", "export type Point = {", "export type Extra = {note: string};")
}

func TestOutside_RecursiveAndGenericTypes(t *testing.T) {
	output, input := trimWithGeo(t, `import type { TreeNode, Page, Address } from 'geo';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(tree: TreeNode) => Promise<Page<Address>>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], "export type TreeNode = {children: TreeNode[]; value: string};")
}

func TestOutside_ClassesKeepTheirNameMembersAndPrivateMarker(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Money, Priced, GeoError } from 'geo';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(m: Money, p: Priced) => Promise<GeoError>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], "export declare class Money {", "#private;", "private secret;", "get rounded(): number;",
		"export declare class Priced {", "label: string;", "export declare class GeoError {")
	assertLacks(t, output.Files["_outside/geo.d.ts"], "zero")
}

func TestOutside_EnumsAndConstEnums(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Role, Level } from 'geo';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(r: Role, l: Level) => Promise<Role.Admin>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], "export declare enum Role { Admin = 'admin', User = 'user' }")
}

func TestOutside_UniqueSymbolBrandsAndNonEnumerableMembers(t *testing.T) {
	output, input := trimWithGeo(t, `import type { UserId, Meta } from 'geo';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(id: UserId) => Promise<Meta>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], "declare const brand: unique symbol;", "[brand]: 'UserId'", "@nonEnumerable")
}

func TestOutside_ImportTypesNamespacesAndTypeofValues(t *testing.T) {
	output, input := trimWithGeo(t, `import type * as geo from 'geo';
import type { origin } from 'geo';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(a: geo.Geo.Area, b: import("geo").Area, c: typeof origin) => Promise<void>>;`), nil)
	assertSelfContained(t, output, input)
}

func TestOutside_ATypeofProjectValueTypedByAnOutsideTypePrintsTheValueType(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page, Address } from 'geo';
declare const book: Page<Address>;
export type Book = typeof book;
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Book>>;`), nil)
	assertSelfContained(t, output, input)
	assertLacks(t, output.Files["index.d.ts"], "declare const book")
}

func TestOutside_AProjectInterfaceExtendingAnOutsideOneImportsIt(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Address, Money } from 'geo';
export interface Office extends Address { floor: number }
export declare class Wallet extends Money { owner: string }
`+apiOf(`get: import("@mionjs/router").PublicRoute<(o: Office) => Promise<Wallet>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["index.d.ts"], "from './_outside/geo.js';", "extends Address", "extends Money")
}

// TestOutside_AnExtendsImportTakesANameTheFileLeavesFree: a kept declaration takes the name, a comment does not.
func TestOutside_AnExtendsImportTakesANameTheFileLeavesFree(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Money as GeoMoney } from 'geo';
export interface Money { cents: number }
/** Wallet extends GeoMoney, the geo Money. */
export declare class Wallet extends GeoMoney { owner: Money }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Wallet>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["index.d.ts"], "import {Money as Money$2} from './_outside/geo.js';", "extends Money$2 {")
	commented, input := trimWithGeo(t, `import type { Money } from 'geo';
/** Wallet extends Money, a Money with an owner. */
export declare class Wallet extends Money { owner: string }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Wallet>>;`), nil)
	assertSelfContained(t, commented, input)
	assertContains(t, commented.Files["index.d.ts"], "import {Money} from './_outside/geo.js';", "extends Money {")
}

// TestOutside_AnExtendsImportGoesAfterTheReferenceDirectives: before the next comment or statement doc, so a
// directive stays one and a doc stays on its declaration.
func TestOutside_AnExtendsImportGoesAfterTheReferenceDirectives(t *testing.T) {
	const wallet = "/** Wallet doc. */\nexport declare class Wallet extends Money { owner: string }\n"
	const imported = "import {Money} from './_outside/geo.js';\n"
	for name, test := range map[string]struct{ source, want string }{
		"header comments around": {
			"// Server header.\n/// <reference types=\"node\" />\n// Wallet notes.\nimport type { Money } from 'geo';\n" + wallet,
			"// Server header.\n/// <reference types=\"node\" />\n" + imported + "// Wallet notes.\n\n" + wallet,
		},
		"JSDoc header above": {
			"/** API */\n/// <reference types=\"node\" />\n" + wallet + "import type { Money } from 'geo';\n",
			"/** API */\n/// <reference types=\"node\" />\n" + imported + wallet,
		},
	} {
		output, input := trimWithGeo(t, test.source+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Wallet>>;`), nil)
		assertSelfContained(t, output, input)
		if index := output.Files["index.d.ts"]; !strings.HasPrefix(index, test.want) {
			t.Errorf("%s: want the import right after the directive:\n%s\ngot:\n%s", name, test.want, index)
		}
	}
}

func TestOutside_AnOutsideTypeOverAProjectTypeKeepsTheProjectOne(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page } from 'geo';
export declare class Owner { name: string }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Page<Owner>>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], `import("../index.js").Owner`)
	assertLacks(t, output.Files["_outside/geo.d.ts"], "declare class Owner")
}

func TestOutside_AProjectClassWithParamsKeepsTheProjectOne(t *testing.T) {
	const limited = `limited: TF.FormattedObject<import("../index.js").Owner, {minProperties: 1}>`
	// Members print sorted, so the class with params is collected before the plain one.
	assertContains(t, printSized(t, "Owner", "limited: Limited<T>; plain: T"), limited, `plain: import("../index.js").Owner`)
	assertContains(t, printSized(t, "Owner", "limited: Limited<T>"), limited)
	// A bare name would mean Crate<unknown>, so the instance ships its own declaration.
	assertContains(t, printSized(t, "Crate<string>", "limited: Limited<T>"), "class Crate", "load: string")
}

// printSized prints an API whose package type has members over the project class owner; the class must stay declared once.
func printSized(t *testing.T, owner, members string) string {
	t.Helper()
	output, input := trimWithGeo(t, `import type { Sized } from 'sized';
export declare class Owner { #secret; name: string }
export declare class Crate<T = unknown> { load: T }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Sized<`+owner+`>>>; own: import("@mionjs/router").PublicRoute<() => Promise<Owner>>;`), map[string]string{
		"node_modules/@mionjs/run-types/package.json": `{"name": "@mionjs/run-types", "exports": {"./formats": {"types": "./formats.d.ts"}}}`,
		"node_modules/@mionjs/run-types/formats.d.ts": `declare const __rtFormatName: unique symbol;
declare const __rtFormatParams: unique symbol;
export type FormattedObject<Base extends object, P> = Base & { readonly [__rtFormatName]?: 'formattedObject'; readonly [__rtFormatParams]?: P };
`,
		"node_modules/sized/package.json": `{"name": "sized", "types": "index.d.ts"}`,
		"node_modules/sized/index.d.ts": `import type * as TF from '@mionjs/run-types/formats';
type Limited<T extends object> = TF.FormattedObject<T, {minProperties: 1}>;
export type Sized<T extends object> = { ` + members + ` };
`})
	assertSelfContained(t, output, input)
	printed := strings.Join(mapValues(output.Files), "\n")
	if count := strings.Count(printed, "class Owner"); count != 1 {
		t.Errorf("Owner is declared %d times:\n%s", count, printed)
	}
	return printed
}

func TestOutside_ATemplateOrLiteralJoinedToAFormatPrintsBoth(t *testing.T) {
	output, input := trimWithGeo(t, "import type { LibUser } from 'lib-user';\n"+
		apiOf(`get: import("@mionjs/router").PublicRoute<(user: LibUser) => Promise<LibUser>>;`), map[string]string{
		"node_modules/@mionjs/run-types/package.json": `{"name": "@mionjs/run-types", "exports": {"./formats": {"types": "./formats.d.ts"}}}`,
		"node_modules/@mionjs/run-types/formats.d.ts": `declare const __rtFormatName: unique symbol;
declare const __rtFormatParams: unique symbol;
export type String<P> = string & { readonly [__rtFormatName]?: 'stringFormat'; readonly [__rtFormatParams]?: P };
export type Number<P> = number & { readonly [__rtFormatName]?: 'numberFormat'; readonly [__rtFormatParams]?: P };
export type BigInt<P> = bigint & { readonly [__rtFormatName]?: 'bigintFormat'; readonly [__rtFormatParams]?: P };
`,
		"node_modules/lib-user/package.json": `{"name": "lib-user", "types": "index.d.ts"}`,
		"node_modules/lib-user/index.d.ts": "import type * as TF from '@mionjs/run-types/formats';\n" +
			"type Id = `id-${string}` & TF.String<{maxLength: 6}>;\n" +
			"export type LibUser = {id: Id; list: Id[]; either: Id | number; tagged: Id & {tag?: 'x'}; role: 'abc' & TF.String<{maxLength: 6}>; byId: Record<Id, number>; five: 5 & TF.Number<{max: 6}>; big: 5n & TF.BigInt<{max: 6n}>};\n",
	})
	assertSelfContained(t, output, input)
	assertContains(t, strings.Join(mapValues(output.Files), "\n"),
		"id: (`id-${string}` & TF.String<{maxLength: 6}>)", "(`id-${string}` & TF.String<{maxLength: 6}>)[]", "('abc' & TF.String<{maxLength: 6}>)",
		"[key: (`id-${string}` & TF.String<{maxLength: 6}>)]: number", "(5 & TF.Number<{max: 6}>)", "(5n & TF.BigInt<{max: 6n}>)")
}

func TestOutside_ARecursiveMapOrSetKeepsThePlatformName(t *testing.T) {
	output, input := trimWithGeo(t, "import type { Dir, Nest } from 'tree';\n"+
		apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<{dir: Dir; nest: Nest}>>;`), map[string]string{
		"node_modules/tree/package.json": `{"name": "tree", "types": "index.d.ts"}`,
		"node_modules/tree/index.d.ts":   "export type Dir = Map<string, Dir>;\nexport type Nest = Set<Nest>;\n",
	})
	assertSelfContained(t, output, input)
	printed := strings.Join(mapValues(output.Files), "\n")
	for _, shadowed := range []string{"type Map ", "type Set "} {
		if strings.Contains(printed, shadowed) {
			t.Errorf("an alias hides the platform class it is made of:\n%s", printed)
		}
	}
}

// Fuzz seed 39249346902: `keyof Role` (a string enum) holds `typeof Symbol.iterator`.
func TestOutside_AnOutsideGenericOverAKeyofThroughANamespaceFunctionMemberPrints(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page, Role, UserId } from 'geo';
export interface Owner { role: keyof Role; id: keyof UserId }
export declare namespace Shop {
    interface Inner { list: (input: Page<Owner>) => Page<Owner>; }
}
`+apiOf(`get: import("@mionjs/router").PublicRoute<(s: Shop.Inner) => Promise<void>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], "typeof Symbol.iterator", "declare const brand: unique symbol;", "typeof brand")
}

func TestOutside_ATypeParameterKeepsTheImportWithAWarning(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page } from 'geo';
export type Paged<T> = Page<T>;
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Paged<string>>>;`), nil)
	if strings.Join(output.Externals, ",") != "@mionjs/router,geo" || len(output.Warnings) != 1 || !strings.Contains(output.Warnings[0], "type parameter") {
		t.Errorf("a use over a type parameter must stay an import with a warning, got peers %v warnings %v", output.Externals, output.Warnings)
	}
	assertChecks(t, input, output)
	if _, problems := clientMemberIDs(t, input, output, nil); len(problems) == 0 {
		t.Errorf("the parity client must fail on a package import it lacks, or it proves nothing")
	}
}

// nodeTypesDTS is a node typings stub with a global class and an ambient module class, both platform.
const nodeTypesDTS = `declare class Socketish { remote: string; close(): void }
declare module 'node:http' { export class IncomingMessage { url?: string; headers: Record<string, string> } }
`

func TestOutside_PlatformTypesStayAndTheEntryLoadsThem(t *testing.T) {
	output, input := trimWithGeo(t, `import type { IncomingMessage } from 'node:http';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(s: Socketish, m: IncomingMessage) => Promise<void>>;`),
		map[string]string{"node_modules/@types/node/index.d.ts": nodeTypesDTS})
	assertSelfContained(t, output, input, "@types/node")
	assertContains(t, output.Files["index.d.ts"], `/// <reference types="node" />`, "import type { IncomingMessage } from 'node:http';")
	assertLacks(t, strings.Join(mapValues(output.Files), "\n"), "class Socketish", "class IncomingMessage")
}

func TestOutside_APrintedTypeNamingAPlatformClassSpellsItWhereItIsDeclared(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Conn } from 'conn';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(c: Conn) => Promise<void>>;`),
		map[string]string{
			"node_modules/@types/node/index.d.ts": nodeTypesDTS,
			"node_modules/conn/package.json":      `{"name": "conn", "types": "index.d.ts"}`,
			"node_modules/conn/index.d.ts":        "import type { IncomingMessage } from 'node:http';\nexport interface Conn { socket: Socketish; request: IncomingMessage }\n",
		})
	assertSelfContained(t, output, input, "@types/node")
	assertContains(t, output.Files["_outside/conn.d.ts"], "socket: Socketish", `request: import("node:http").IncomingMessage`)
	assertContains(t, output.Files["index.d.ts"], `/// <reference types="node" />`)
}

func TestOutside_ADomTypeAddsItsLibReference(t *testing.T) {
	output, input := trimWithGeo(t, apiOf(`get: import("@mionjs/router").PublicRoute<(b: Blob) => Promise<void>>;`),
		map[string]string{"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler", "strict": true, "lib": ["ES2022", "DOM"], "types": []}, "include": ["src"]}`})
	assertContains(t, output.Files["index.d.ts"], `/// <reference lib="dom" />`)
	assertLacks(t, output.Files["index.d.ts"], `reference lib="es`)
	assertSelfContained(t, output, input)
}

func TestOutside_AMappedIndexOverAnOutsideTypePrintsTheTypeAlone(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Address } from 'geo';
export type Copy = { [K in keyof Address]: Address[K] };
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Copy>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["index.d.ts"], `[K in keyof import("./_outside/geo.js").Address]: import("./_outside/geo.js").Address[K]`)
}

func TestOutside_AConditionalTrueBranchPrintsTheTypeItNames(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Address } from 'geo';
export type Kept = Address extends object ? Address : never;
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Kept>>;`), nil)
	assertSelfContained(t, output, input)
	assertLacks(t, output.Files["_outside/geo.d.ts"], "= unknown")
}

// TestOutside_AGlobalMemberOnlyAPrintedTypeReachesShips: a project class kept late still ships the global member it reads.
func TestOutside_AGlobalMemberOnlyAPrintedTypeReachesShips(t *testing.T) {
	output, input := trimFilesWithGeo(t, map[string]string{
		"index.d.ts":  "import type { Page } from 'geo';\nimport type { Owner } from './owner.ts';\n" + apiOf(`get: import("@mionjs/router").PublicRoute<(u: Used) => Promise<Page<Owner>>>;`),
		"owner.d.ts":  "export declare class Owner { badge: Branded }\n",
		"global.d.ts": "declare global {\n    interface Used { a: string }\n    interface Branded { tag: string }\n}\nexport {};\n",
	}, nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["global.d.ts"], "interface Used", "interface Branded")
}

func TestOutside_MoreDeclarationShapes(t *testing.T) {
	extra := map[string]string{
		"node_modules/@types/node/index.d.ts": nodeTypesDTS + "declare module 'node:http' { export interface RequestOptions { host?: string } }\n",
		"node_modules/legacy/package.json":    `{"name": "legacy", "types": "index.d.ts"}`,
		"node_modules/legacy/index.d.ts":      "declare namespace Legacy { interface Config { port: number } }\ndeclare const Legacy: { version: string };\nexport = Legacy;\n",
		"node_modules/sub/package.json":       `{"name": "sub", "exports": {"./models": {"types": "./models.d.ts"}}}`,
		"node_modules/sub/models.d.ts":        "export interface Model { id: string }\n",
		"node_modules/merged/package.json":    `{"name": "merged", "types": "index.d.ts"}`,
		"node_modules/merged/index.d.ts":      "export interface Both { a: string }\nexport declare namespace Both { const tag: string }\nexport interface Global2 { g: Glob }\ndeclare global { interface Glob { deep: number } }\n",
	}
	output, input := trimWithGeo(t, `import type Legacy = require('legacy');
import type { Model } from 'sub/models';
import type { Both, Global2 } from 'merged';
import type { RequestOptions } from 'node:http';
`+apiOf(`get: import("@mionjs/router").PublicRoute<(c: Legacy.Config, m: Model, b: Both, g: Global2, r: RequestOptions) => Promise<void>>;`), extra)
	assertSelfContained(t, output, input, "@types/node")
	assertContains(t, output.Files["index.d.ts"], "import type { RequestOptions } from 'node:http';")
}

// TestOutside_ReferenceLinesNameTheTypesEntry: a subpath entry is kept as written; ES libs follow the client's target.
func TestOutside_ReferenceLinesNameTheTypesEntry(t *testing.T) {
	state := &outsideState{environment: map[string]bool{"vite": true, "@types/node": true, "@types/scope__pkg": true}, libs: map[string]bool{
		"es2022": true, "es2022.full": true, "es5": true, "esnext": true, "decorators.legacy": true, "dom": true, "es2021.weakref": true}}
	var lines []string
	for _, ref := range state.references([]string{"vite/client", "node"}) {
		lines = append(lines, ref.line())
	}
	got := strings.Join(lines, "\n")
	want := strings.Join([]string{`/// <reference types="node" />`, `/// <reference types="@scope/pkg" />`, `/// <reference types="vite/client" />`,
		`/// <reference lib="dom" />`}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestOutside_AMionClassInsideAPrintedTypeStaysAMionImport(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Outcome } from 'wrap';
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Outcome>>;`), map[string]string{
		"node_modules/@mionjs/core/package.json": `{"name": "@mionjs/core", "types": "index.d.ts"}`,
		"node_modules/@mionjs/core/index.d.ts":   "export declare class RpcError { type: string; message: string }\n",
		"node_modules/wrap/package.json":         `{"name": "wrap", "types": "index.d.ts"}`,
		"node_modules/wrap/index.d.ts":           "import type { RpcError } from '@mionjs/core';\nexport interface Outcome { error: RpcError | null }\n",
	})
	assertSelfContained(t, output, input, "@mionjs/core")
	assertContains(t, output.Files["_outside/wrap.d.ts"], `import("@mionjs/core").RpcError`)
}

func TestOutside_AnUnexportedProjectClassAPrintedTypeNamesShipsShared(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page } from 'geo';
declare class Hidden { secret: string }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Page<Hidden>>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/_shared.d.ts"], "export declare class Hidden {")
}

// Fuzz seed 39803810701: a kept class prints no body, so the hidden class its default names stays out of _shared.
func TestOutside_AKeptClassDefaultingToAnUnexportedOneShipsNothingShared(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page } from 'geo';
declare class Hidden { secret: string }
export declare class Box<T = Hidden> { value: T }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Page<Box>>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/geo.d.ts"], `import("../index.js").Box`)
	if shared, ok := output.Files["_outside/_shared.d.ts"]; ok {
		t.Errorf("nothing should ship shared:\n%s", shared)
	}
	assertTrimsAgainTheSame(t, output, input)
}

func TestOutside_AGenericProjectClassWithAnArgumentShipsShared(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Page, Address } from 'geo';
export declare class Box<T> { value: T }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Page<Box<Address>>>>;`), nil)
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["_outside/_shared.d.ts"], "export declare class Box {")
	assertLacks(t, output.Files["_outside/geo.d.ts"], `import("../index.js").Box`)
	assertTrimsAgainTheSame(t, output, input)
}

func TestOutside_AMionClassNamingAnUnexportedShapeShipsNothingShared(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Outcome } from 'wrap';
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Outcome>>;`), map[string]string{
		"node_modules/@mionjs/core/package.json": `{"name": "@mionjs/core", "types": "index.d.ts"}`,
		"node_modules/@mionjs/core/index.d.ts":   "interface Tree { kids: Tree[] }\nexport declare class RpcError { tree: Tree }\n",
		"node_modules/wrap/package.json":         `{"name": "wrap", "types": "index.d.ts"}`,
		"node_modules/wrap/index.d.ts":           "import type { RpcError } from '@mionjs/core';\nexport interface Outcome { error: RpcError | null }\n",
	})
	assertSelfContained(t, output, input, "@mionjs/core")
	assertContains(t, output.Files["_outside/wrap.d.ts"], `import("@mionjs/core").RpcError`)
	if shared, ok := output.Files["_outside/_shared.d.ts"]; ok {
		t.Errorf("nothing should ship shared:\n%s", shared)
	}
	assertTrimsAgainTheSame(t, output, input)
}

// TestOutside_AnExtendsOfAnOutsideAliasOfAMionClassImportsTheClassFromItsPackage: an `extends` needs a binding.
func TestOutside_AnExtendsOfAnOutsideAliasOfAMionClassImportsTheClassFromItsPackage(t *testing.T) {
	output, input := trimWithGeo(t, `import type { Failure } from 'wrap';
export interface Outcome extends Failure { retry: boolean }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Outcome>>;`), map[string]string{
		"node_modules/@mionjs/core/package.json": `{"name": "@mionjs/core", "types": "index.d.ts"}`,
		"node_modules/@mionjs/core/index.d.ts":   "export declare class RpcError { type: string; message: string }\n",
		"node_modules/wrap/package.json":         `{"name": "wrap", "types": "index.d.ts"}`,
		"node_modules/wrap/index.d.ts":           "import type { RpcError } from '@mionjs/core';\nexport type Failure = RpcError;\n",
	})
	assertSelfContained(t, output, input, "@mionjs/core")
	assertContains(t, output.Files["index.d.ts"], "import {RpcError} from '@mionjs/core';", "extends RpcError {")
}

func TestOutside_AnExtendsOfANamespacedClassImportsItsNamespace(t *testing.T) {
	output, input := trimWithGeo(t, `import type { TF } from 'wrap';
export interface Outcome extends TF { retry: boolean }
`+apiOf(`get: import("@mionjs/router").PublicRoute<() => Promise<Outcome>>;`), map[string]string{
		"node_modules/wrap/package.json": `{"name": "wrap", "types": "index.d.ts"}`,
		"node_modules/wrap/index.d.ts":   "export declare class TF { code: string }\n",
	})
	assertSelfContained(t, output, input)
	assertContains(t, output.Files["index.d.ts"], "import {TF$2} from './_outside/wrap.js';", "extends TF$2.TF {")
}

func assertTrimsAgainTheSame(t *testing.T, output *Output, input Input) {
	t.Helper()
	again, err := Trim(Input{Cwd: input.Cwd, TsconfigPath: input.TsconfigPath, DeclarationDir: input.DeclarationDir, Declarations: absoluteFiles(input, output.Files), Entry: input.Entry})
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range oracleSameFiles("trimming the output again", output.Files, again.Files) {
		t.Error(failure)
	}
}

func TestOutside_AProjectFileUnderOutsideCollides(t *testing.T) {
	_, _, err := tryTrimIn(t, map[string]string{
		"index.d.ts":        "import type { Address } from 'geo';\nimport type { Local } from './_outside/geo.ts';\n" + apiOf(`get: import("@mionjs/router").PublicRoute<(a: Address, l: Local) => Promise<void>>;`),
		"_outside/geo.d.ts": "export type Local = { l: string };\n",
	}, "", map[string]string{
		"node_modules/geo/package.json": `{"name": "geo", "types": "index.d.ts"}`,
		"node_modules/geo/index.d.ts":   geoDTS,
		"node_modules/geo/extra.d.ts":   "export type Extra = { note: string };\n",
	})
	if err == nil || !strings.Contains(err.Error(), "the project emits _outside/geo.d.ts") {
		t.Fatalf("a project file at a printed file's path must stop the build, got %v", err)
	}
}

func TestOutside_AScriptFileExtendingAnOutsideGlobalKeepsTheImport(t *testing.T) {
	output, input := trimFilesWithGeo(t, map[string]string{
		"index.d.ts":  "import 'glob-pkg';\n" + apiOf(`get: import("@mionjs/router").PublicRoute<(o: Office) => Promise<void>>;`),
		"office.d.ts": "interface Office extends GlobBase { floor: number }\n",
	}, map[string]string{
		"node_modules/glob-pkg/package.json": `{"name": "glob-pkg", "types": "index.d.ts"}`,
		"node_modules/glob-pkg/index.d.ts":   "export {};\ndeclare global { interface GlobBase { g: string } }\n",
	})
	if !slices.ContainsFunc(output.Warnings, func(warning string) bool { return strings.Contains(warning, "script file") }) {
		t.Errorf("an extends clause in a script file must stay an import with a warning, got %v", output.Warnings)
	}
	assertChecks(t, input, output)
}

// typeNodeKinds: `arm:` kinds go through visitTypeUse, `climbed:` kinds widen a use (climbUse), `walked:` only visit children.
var typeNodeKinds = map[ast.Kind]string{
	ast.KindTypeReference:               "arm: transformTypeReference",
	ast.KindExpressionWithTypeArguments: "arm: transformExpressionWithTypeArguments",
	ast.KindImportType:                  "arm: transformImportType",
	ast.KindTypeQuery:                   "arm: transformTypeQuery",
	ast.KindIndexedAccessType:           "climbed: `X[K]` prints the member it reads",
	ast.KindParenthesizedType:           "climbed: parentheses add nothing",
	ast.KindTypePredicate:               "walked: `x is T`",
	ast.KindFunctionType:                "walked",
	ast.KindConstructorType:             "walked",
	ast.KindTypeLiteral:                 "walked",
	ast.KindArrayType:                   "walked",
	ast.KindTupleType:                   "walked",
	ast.KindOptionalType:                "walked",
	ast.KindRestType:                    "walked",
	ast.KindUnionType:                   "walked",
	ast.KindIntersectionType:            "walked",
	ast.KindConditionalType:             "walked",
	ast.KindInferType:                   "walked",
	ast.KindThisType:                    "walked: hasFreeTypeParameters keeps a use naming `this` as written",
	ast.KindTypeOperator:                "walked",
	ast.KindMappedType:                  "walked",
	ast.KindLiteralType:                 "walked",
	ast.KindNamedTupleMember:            "walked",
	ast.KindTemplateLiteralType:         "walked",
	ast.KindTemplateLiteralTypeSpan:     "walked",
}

const typeNodeKindsSample = `export declare class Base { a: string }
export declare class Derived extends Base {}
declare const value: { a: string };
export type Sample = {
  ref: Base; query: typeof value; imported: import('./sample.js').Base;
  fn: (x: string) => void; ctor: new () => Base; literal: { a: string }; array: string[];
  tuple: [string, number?, ...boolean[]]; named: [first: string];
  union: string | number; both: { a: string } & { b: string };
  conditional: Base extends Array<infer U> ? U : never; paren: (string); op: keyof Base;
  indexed: Base['a']; mapped: { [K in 'a']: K }; lit: 'x'; tpl: ` + "`a${string}`" + `;
};
export declare function guard(x: unknown): x is Base;
export interface Self { me(): this }
`

// TestOutside_EveryTypeNodeKindHasARow: visitTypeUse must answer exactly the `arm:` rows.
func TestOutside_EveryTypeNodeKindHasARow(t *testing.T) {
	kinds := []ast.Kind{ast.KindExpressionWithTypeArguments}
	for kind := ast.KindFirstTypeNode; kind <= ast.KindLastTypeNode; kind++ {
		kinds = append(kinds, kind)
	}
	for _, kind := range kinds {
		if _, ok := typeNodeKinds[kind]; !ok {
			t.Errorf("syntax kind %v has no row in typeNodeKinds: say which arm visits it, or that it is climbed or walked", kind)
		}
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "tsconfig.json"), `{"compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler", "strict": true}}`)
	declarationDir := filepath.Join(dir, "decl")
	samplePath := filepath.Join(declarationDir, "sample.d.ts")
	trimmer, release, err := newTrimmer(Input{Cwd: dir, TsconfigPath: filepath.Join(dir, "tsconfig.json"), DeclarationDir: declarationDir},
		map[string]string{samplePath: typeNodeKindsSample})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	trimmer.outside = newOutsideState(trimmer)
	file := trimmer.files[samplePath]
	seen := map[ast.Kind]bool{}
	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		if row, ok := typeNodeKinds[node.Kind]; ok {
			seen[node.Kind] = true
			if _, visited := trimmer.visitTypeUse(file, node); visited != strings.HasPrefix(row, "arm:") {
				t.Errorf("syntax kind %v: visitTypeUse says %v, its row says %q", node.Kind, visited, row)
			}
		}
		node.ForEachChild(walk)
		return false
	}
	walk(file.source.AsNode())
	for kind := range typeNodeKinds {
		if !seen[kind] {
			t.Errorf("syntax kind %v has a row but typeNodeKindsSample never writes one", kind)
		}
	}
}
