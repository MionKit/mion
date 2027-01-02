---
type: fix
spec: guidelines
size: complex
status: done
created: 2027-01-01
final-size: complex
---

# Types that extend or patch a built-in

## Size

`complex`: a new answer for a whole kind of type, in every function, breaking for the code that has one.
Final: complex. Two rules in the reader of types (`extends` is `&`, a merge changes nothing), one walk for classes, one
warning. Every step and every table row of the plan shipped.

## Order

Part of the one breaking release, after `own-type-named-map-or-set`.

## Intent

What mion cannot honour is a build error, never silently ignored (owner, 2026-12-31). For a patched built-in our functions
work on Node, patched or not (owner, 2027-01-01).

## Context

Run on `main`, 2027-01-01.

**1. Extended.** mion reads the type as an object with the members of the built-in:

```ts
class Prices extends Map<string, Date> {} // JSON of one item: {"size":1}
class Day extends Date { label = 'hi' } // {"label":"hi"}, the date is gone
interface Meeting extends Date { label: string } // the same
```

- By default the build stops with `data-only-types-non-data`, which lists the methods of `Date` and never says what is wrong
  or what to write. With `onlyDataTypes: false` the data is lost, with no error.
- `URL` is written as an object of its parts. A class that extends `Array` is refused by validate.
- `class L<K> extends Array<string> {k!: K}` reads `L<number>` as `number[]`: the first type argument is taken for the item
  type. `class B extends Promise<string> {j = ''}` is read as an object, with no error.
- The same written with `&` is right already: `Date & {label: string}` is `data-object-joined-with-builtin`, and
  `Date & {readonly __brand: 'Day'}` is a date.
- scriptc 0.6.1 refuses a class that extends `Map`. It compiles one that extends `Date` or `Array`.

**2. Patched.**

```ts
declare global { interface Date { label: string } }
```

- `Date`, `Map`, `Set`, lists and `Temporal` stay what they are. `label` is dropped with no message.
- **Bug:** a `URL` patched in a `.ts` file, even with only a method, is read as a plain object:
  `{"hash":"","host":"a.b",…}`. Patched in a `.d.ts` file it stays a `URL`.
- scriptc refuses code that reads or writes the patched member. Nothing to do there.

## Direction

Decided by the owner, 2027-01-01:

- One rule for `&` and `extends`. Only brand members: the built-in. Anything else: the build error
  `data-object-joined-with-builtin`, which says to write `{date: Date; label: string}`. Both settings of `onlyDataTypes`.
- A patched built-in stays the built-in in every function, `URL` too.
- A patched data member is dropped with a warning that names it. A patched method gives none.

Say in the plan what a class with no members of its own gets (`class Prices extends Map<string, Date> {}`), since the decoder
would give back a plain `Map`. Recommended: the error. Say also what a class that extends `RegExp`, `Error`, `Promise` or a
typed array gets: those keep the answer they have joined with `&`.

## Docs

The collections page and the page on brands: one line each. The page of the error: `extends`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- No type that extends a built-in loses data without an error, for each built-in, as a class and as an interface, through both
  call shapes.
- `interface Day extends Date { readonly __brand: 'Day' }` gives the same functions as `Date & {readonly __brand: 'Day'}`.
- A `URL` patched in a `.ts` file gives the JSON of a `URL`, and its id and code are those of an unpatched one.
- The release notes name the new errors.
- The simplify-docs and simplify-comments passes ran, each as its own commit.

## Shipped, where it differs from the plan

- The disk cache version went to 83: an id kept its name and got another body for a class that extends a built-in.
- A list of such a class (`{deep: Stamp[]}`) gave no error, because the list was dropped as "not data" first. Now it does.
- A class needs both `serialize` and `deserialize`: without the second it is read back empty. Its registration is found by
  id, and by name only when the class is generic: another class of the same name does not count.
- A registered class whose base class is not registered builds: only the class the type names is asked.
- The `registerClassSerializer` call itself never gets the error.
- `Float32Array` extended by a types package keeps its own name in the reflected node. It was `Uint8Array`.
- A built-in the project declares whole itself, as a stand-in for a missing lib, gives no patch warning.
- The five questions: yes to each recommendation. For question 1 a platform or `@types` declaration that adds a member keeps
  the answer it had: "not data".
- `NodeJS.ProcessEnv` with members of the project stays the project's type, unlike `Error`: no runtime value has that name,
  and it is made to be filled. So for every platform interface without a value.
- An interface of the TypeScript lib over a list (`RegExpMatchArray`, `TemplateStringsArray`) stays "not data", as on main.
- Findings A, B and C are the todo about registered classes that extend a list or hold no data.

## Plan: one rule for `&` and `extends` (approved 2027-01-01)

### 3. Change, in build order
1. **Lists by real type.** The id walk, the node walk, `KindOf` and the tuple merge ask TypeScript "is it an array", not "is it like an array". Today `interface Page<T> extends Array<T> {next: string}` gets the SAME id as `string[]` and `next` is lost with no message, in both settings of `onlyDataTypes`. Files: `typeid.go`, `serialize.go`, `tuplemerge.go`.
2. **Interfaces.** `typeid.Readable` (the one place both walks ask "what do I read this type as") reads the interface as the join the user could have written:
   ```ts
   interface Day extends Date {readonly __brand: 'Day'}   // read as Date & Pick<Day, '__brand'>
   interface Prices extends Map<string, Date> {}          // read as Map<string, Date>
   interface Meeting extends Date {label: string}         // read as Date & Meeting: the existing error
   ```
   Every `&` rule then answers by itself: ids, nodes, brands, formats, the error, mocks that throw, convert. No second rule. Two steps, generics and several bases included. New file `typeid/extended_builtin.go`.
3. **Classes.** A class alone keeps its node, since a registered serializer needs it. The walk that reports refused joins also reports a class whose chain reaches a built-in, unless the program registers a `serialize` for that class name (the runtime looks it up by id, then name). A class inside an `&` or as the base of an interface: the error, always. File `resolver/joined_objects.go` (and its guard in `format_site_checks.go`). The whole program is scanned for registrations only when such a class is met.
4. **Patched `URL`.** `IsNativeUrl` drops its "a `.ts` file added a member" test.
5. **Patch warning**, `data-patched-member-dropped`. Beside `onlyDataTypesDiagnostics`: per program, once and lazily, list the data members your own code adds to Date, Map, Set, URL, Array, ReadonlyArray, ReadonlyMap, ReadonlySet and the Temporal types. No patch: nothing more runs. With a patch: each call whose functions read that built-in gets one warning per built-in, naming the members. So no type of the program is warned about by itself, only calls that read it. None for a method, a brand member, or anything a platform, `@types` or other `node_modules` file declares. None for `Object`, `String`, `Number`, `Function`.
6. **Message and error page.** Headline: also says `extends`, and to write `{date: Date; label: string}`. For a class: "class `Meeting` extends `Date`", and that a registered serializer is the other way.
7. Tests, docs, release note.

### Table
`I` interface, `C` class. "error" = `data-object-joined-with-builtin`. Today's first answer is for `onlyDataTypes: false`; with it on (default), today is `data-only-types-non-data` for every row of the first two blocks except where said. After: the same answer in both settings, except that classes also keep today's method list beside the new error (question 3).

**Date, Map, Set, URL, Temporal.PlainDate**
| form | today | after |
|---|---|---|
| I + `label` | data lost: `{"label":"hi"}`; Map `{"label":"hi","size":1}`; URL and Temporal an object of their parts | error |
| I + method only | Date: every function throws; others as above without label | error |
| I + brand | valid=false for every value, `{}` / `{"size":1}` / parts | the built-in, same id as `B & brand` |
| I + nothing | as method only | the built-in, same id as `B` |
| C + field / method / nothing | as I | error, unless a serializer is registered |
| `B & {label}` | error | error |
| `B & brand` | the built-in | same |
| two steps | as one step | as one step |

**Array, tuple**
| form | today | after |
|---|---|---|
| I + `label`, method | valid=false, `{"0":"a","length":1}` | error |
| I + brand / nothing | the same wrong object | the list or tuple, id of `&` / of the plain one |
| C, any (Array only) | the same | error, or serializer |
| `class L<K> extends Array<string>` as `L<number>` | read as `number[]`, NO message in either setting | error |
| `Page<T> extends Array<T> {next}` | read as `T[]`, `next` lost, NO message in either setting | error |
| `Rows<T> extends Array<T> {}` | `T[]` | same |
| `&` forms | error / list | same |

**RegExp, Promise**
| form | today | after |
|---|---|---|
| I, any | RegExp: object of its parts. Promise: `{"label":"hi"}` or throws | "not data" error, as with `&` |
| C, any | same as I | error, or serializer (question 2) |
| `&` forms | "not data" error | same |

**Error, Blob**: no change. An interface or class is read by its members (`{"name","message","label"}`), same id as the `&` form. They already agree, as the todo asks.
**Uint8Array, ArrayBuffer**: no change, every form is the "not data" error.

Static and value call shapes gave one id in every row, before and after.

**What the other tools say of the accepted forms (run):**
- `DataOnly`, `JSONShape`: already right, no change. `DataOnly<Day>` = `Day`, `DataOnly<Prices>` = `Map<string, Date>`; `JSONShape` = `string` and `[string, string][]`.
- `mion convert`, today: error `symbol-keyed member … is not convertible`. After: `Day` → `getRunType<Date & {readonly __brand: 'Day'}>()`, `Prices` → `RT.map(TF.string(), TF.date())`, `Meeting` → "`Meeting` is joined with `Date`: no JSON holds both".
- `mion api-types`: copies the declarations unchanged, before and after. Only the type ids in its `manifest.json` change, for these types. So a client sees a changed API until both sides are rebuilt.

**Registered serializer**
- Works today for a class that extends Date (with a field), Map and URL: encode, decode, parse, validate. Kept, same output after.
- Array: encode and decode work, validate says false and parse throws, today and after (finding A).
- A Date class with only methods: every function throws even when registered, today and after (finding B).
- `registerClassSerializer(Plain)` with no handlers: the date is lost silently today. After: error.

**Real code**: all 109 tsconfigs scanned, 104 load (the other 5 have no source files or need a Nuxt build). No type of ours outside tests extends a data built-in. In dependencies:
- Array: `JSONSchema4Array`, `JSONSchema6Array`, `JSONSchema7Array` (empty: now plain lists, an improvement), `SortedArray`, `NodeArray` (TypeScript), `SourceNodeChunkArray`, range-parser `Ranges`, express `RequestRanges`.
- Map: vitest `CounterMap`, `DefaultMap`.
- Promise: `PromiseWithChild`, `DeferredPromise`, bun's `ShellPromise` and `Query`. RegExp: `EmulatedRegExp`.
No generated function reads any of them, and the error is per call, so nothing of ours stops building. `RegExpMatchArray` of the TypeScript lib stays "not data" (see Shipped).

**Patched built-ins** (patch in a `.ts` file)
| built-in | today | after |
|---|---|---|
| Date, Map, Set, lists, tuple, Temporal | the built-in, no message | same id and code; a data member, optional too, gives the warning; a method none |
| URL | any member, even a method, makes it an object with another id | the `URL`, id and code of an unpatched one, same warning |
| RegExp, Promise, Uint8Array | "not data" | same |
| Object, String, Number, Function | no effect on any type | same, no warning: the member sits on the prototype, no value loses it |
| Error, Blob, ArrayBuffer | ANY member, even a method, turns "not data" into an object, in `.ts` and `.d.ts` | question 1 |

**Ids**: change only for interfaces that extend a data built-in, RegExp or Promise, for `L<K>`-like lists, for a `.ts`-patched `URL`, and for types that name such an interface inside (the lib's `RegExpMatchArray` in a method of a class). Compared against a build of the same base, for the forms in the tables. I found no old id that gets another body, so no cache bump planned (a class did: see Shipped).

**Native, scriptc 0.6.1, run**
- Date, Map, Set: brand and empty interface both build and give Node's answer.
- List: an interface that extends one is refused by scriptc (SC2009); `string[] & brand` works.
- URL: with `extends`, scriptc refuses the value the user passes (SC2002); `URL & brand` works.
- Temporal: refused in every form, the plain one too.
mion adds no error of its own for these: one line in the native page.

### 4. Reuse and new
Reused: `Readable`, `SplitBuiltins`, `RefusedJoin`, `isBrand`, `IsGlobalBuiltIn`, `BaseTypesOf`, the joined-with-built-in error, the registration sites, `onlyDataTypesDiagnostics` as the pattern.
New:
- file `typeid/extended_builtin.go`: nothing today reads `extends` as a join;
- 5 links to checker functions (union, property key, alias instance, instantiate, type mapper), each in the shim's signature test: the checker fills in `Array<T>` and `Pick`, we never build types by hand;
- diagnostic `data-patched-member-dropped` (a warning), asked for by the todo;
- one helper that finds the built-in a class extends. It looks at a node's bases, it is no kind walk.
No new node field, flag, option, public API or layer.

### 5. History
- #1009 (aa151e4) made `&` right; #1003 and #1007 fixed which types count as built-ins. None looked at `extends`: this step feeds `extends` into their rule, so it cannot drift from it.
- The `URL` exception came from the older rule "a user's member makes it the user's type". The owner decided the other way on 2027-01-01.

### 6. Risks
- Breaking: new errors, and new JSON for interfaces that extend a built-in. `!` commits, release note, `behaviour-change` label.
- Speed: `Readable` runs for every type. Types without bases leave at once; I time a full compile before and after.
- Recursion (`interface Tree extends Array<Tree> {__brand}`): run, twins share one id. Added to the id twin tests.
- A class registered in a program the build does not see: the error shows. The message says what to do, and the page says it.
- Files shared with #1014: `typeid.go`, `serialize.go`, `checker_shim.go` and its test, `codes_runtype.go`, the diagnostics catalogs, `slots.json`, `collections.md`. All small, separate spots. With the "moves into parse" work: none in `parse*.go`, `formattransform.go`, router or client.
- Not covered: a class instance is never rebuilt without a serializer; `Partial<Day>` and other mapped types stay objects, as `Partial<Date>` does. `Partial<Meeting>` gives the error.

### 7. Tests
Go, each through both marker shapes:
- `joined_objects_test.go`: every row of the tables, as interface, class, two steps, generic, both `onlyDataTypes` settings; ids equal to the `&` form;
- classes with a serializer, without one, registered with no handlers, registered in another file;
- patch warning: data, optional, method, brand, `.d.ts`, `@types`, two calls, a built-in the call does not read;
- typeid: patched `URL` has the plain id; recursive twins; the shim signatures; convert and api-types.
JS: `packages/run-types/test/features/extendedBuiltins.test.ts` (round trips, mocks valid, both shapes), plus registered classes.
Existing tests that change because they pin today's answer (all Go suites ran on the prototype; these are the only failures. The JS suites did not run yet):
- `AugmentedLibInterfaceIsTheAuthorsAgain`, `UrlAddedMemberIsTheAuthors`, `UrlOneLevelDeeper`: pin the `URL` bug;
- two rows of `LongID_TwinsAgreeAtEveryLimit` use `interface L extends Array<L> {x: string}`, now refused: they get a brand instead;
- `refused_rules_test.go` and one row of convert's `StructuralParamsWithoutABuilderEscape`: a list rule on an EMPTY interface that extends Array is now right; a class stays refused, with the joined-with-a-built-in message instead of the collection one.

### 8. Docs
Collections page (its line on a class or interface that extends Array, Set or Map), the brands section of the formats overview, the native page: one line each. The error page: `extends`. The new warning's page is generated. Breaking: `!` commits + release note naming the new errors and the warning.

### 9. Fuzzing
No new fuzzer: a few fixed type forms, the tables cover them. The typed emit fuzz runs on a few seeds.

### 10. Questions
1. **Patched `Error`, `Blob`, `ArrayBuffer`.** `interface Error {code?: string}` in `declare global` turns `Error` from "not data" into `{"name","message"}`. "A patched built-in stays the built-in" says it should stay "not data"; older tests (`AddedMemberStaysData` and its siblings for `Headers`) say the opposite on purpose. Recommended: yes, patched stays unpatched, for every platform class. It deletes about 60 lines and leaves one rule. It breaks code that patched `Error` to get JSON out of it: they write `interface ApiError {message: string}`.
2. **Class that extends RegExp or Promise.** The todo says it keeps the answer of `&` ("not data"). Recommended: the same error as the other classes, so a registered `class Route extends RegExp` keeps working. Still a build error otherwise.
3. **`onlyDataTypes` and such a class.** Today the default setting lists Map's own methods for it, even when registered, so a registered Map class only builds with the setting off. Recommended: skip the members of a class that extends a built-in there. Then the user reads one clear error, and a registered class builds by default. A plain registered class with a method keeps today's error.
4. **Class with only a brand, or nothing.** Recommended: the error, as the todo recommends for the empty one: `instanceof` and methods are lost on decode.
5. **Patch made by an imported package's `.d.ts`.** Recommended: no warning, the user cannot change it.

**Findings, not built:**
- A. A registered class that extends Array: validate is always false and parse throws, because the object check refuses arrays. `class Names extends Array<string> {tag = 't'}`.
- B. A registered class with no data member of its own (`class Stamp extends Date {iso() {…}}`): `all-members-skipped-root`, every function throws, the user's serializer is never called.
- C. Mocks of a registered Array class are mostly holes: `length` is filled as any number.

### 11. Finish
Gate, `final-size`, spec to `docs/done/` with `status: done`, simplify-docs and simplify-comments as own commits, review-pr, PR with `pre-publish-e2e`, `website`, `behaviour-change`.
