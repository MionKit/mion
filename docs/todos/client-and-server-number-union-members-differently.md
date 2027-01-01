---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-26
---

# A client and a server built apart can number the members of a union differently

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Size

`complex` at least: it changes the JSON format of some unions, and crosses the compiler, every JSON family and the
mocks.

## Intent

A client and a server that share a type must read each other's JSON. Today two members with the same name from
different files are numbered by the order in which the build loads those files. Two builds can load them in another
order, so the server refuses good data, or reads it as the wrong member without any error.

Reproduced with `mion compile` on 2026-12-26, no cache, the shared files identical in both projects:

```ts
// a.ts
export interface Item {
  at: Date;
}
// b.ts
export interface Item {
  qty: bigint;
}
// shared.ts
import type {Item as A} from './a.js';
import type {Item as B} from './b.js';
export type L = A[] | B[];
```

The server imports only `shared.ts`. The client imports `b.ts` first, then `shared.ts`. The client sends an `A[]`:

| what                                           | result on the server                                             |
| ---------------------------------------------- | ---------------------------------------------------------------- |
| JSON `[1,[{"at":"1970-01-01T00:00:00.000Z"}]]` | throws `expected string at $[1][0].qty, got undefined`           |
| compact `[1,[["1970-01-01T00:00:00.000Z"]]]`   | throws `expected bigint at $[1][0][0], got string`               |
| same, with `b.ts` as `Item {at: string}`       | **no error**: `at` comes back as a text, where a `Date` was sent |

The last row also happens with `A | B` directly: the client writes `{"at":[1,"1970-…"]}`, and the server gives a text.

## Context

- A union whose members cannot be told apart by their JSON is sent as `[index, value]`. The same pair is used for one
  property that several object members write differently. The index is the member's place in the union.
- **Cause.** That place is the TypeScript checker's order: by kind, then by name, then, for two types with the same
  name or no name, by the load order of their files, then by the place in the file. The load order depends on what each
  program imports first.
- The type id sorts the members, so both builds give one id (checked: `getRunTypeId<L>()` is the same text on both
  sides). Nothing can notice the difference.
- Also hit: JSON stored by an older build of the same app, when a new import changed the load order.
- Not hit: a union whose members are sent bare and share no property that is written differently.
  `{at: Date} | {qty: bigint}` directly decodes well.
- One build is always right with itself. A disk cache that keeps an old member order is another bug with its own small
  fix. That fix does not help here.
- It needs another load order: seen with `files: ["src/main.ts"]` in both projects, not with `include: ["src"]` in both.
- Owner, 2026-12-31: **option a** below, one fixed order taken from the members' content. The JSON format changes
  once: this change, the case types (`Uppercase<string>`) read as text, and a union member with an `unknown`
  property ship in the same release.

## Direction

The options:

| option                                                                     | what it gives                                  | cost                                                              |
| -------------------------------------------------------------------------- | ---------------------------------------------- | ----------------------------------------------------------------- |
| a. One fixed order, taken from the members' content, for every index sent  | same type id, same numbers, always             | breaks stored JSON and older peers of many unions                 |
| b. The fixed order only for ties (same name or no name, different files)   | cures the example, breaks fewer unions         | two spellings of one type (another name, one id) can still differ |
| c. Send something stable for the member instead of its place               | does not depend on any order                   | longer JSON, breaks every indexed union                           |
| d. Put the member order in the type id                                     | a mismatch can be seen, where ids are compared | good data is still refused; one type gets several ids             |
| e. A build warning for two members with the same name from different files | the user can rename one                        | nothing is cured, and a warning on correct code                   |

Decided: **a**. It is the only one that makes "same type id" mean "same JSON". It leaves the format's shape as it is:
only the numbers change.

Still open, show the owner with the plan: whether only the number in the JSON follows the fixed order, or the member
order everything reads. The second also moves seeded mocks, `unionIndex`, and which member wins when a value fits two.

Owner, 2026-12-31: JSON written with the old numbers is not supported. No version mark and no old reader. The release
notes say that stored JSON must be converted before the update, and that client and server update together.

The fixed order must not depend on file paths, names or the cache. The implementer plans the details.

## Limits

- Until it is built, the way round is to give the two types different names.
- JSON already stored with the old numbers cannot be told from the new one.

## Docs

The JSON round trip guide, existing part on unions, and the JSON schema guide, existing row on unions sent with member
indexes: say what the number means and when it stays the same. The release notes name the break.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The owner saw the open point in the plan.
- The release notes say what to do with stored JSON.
- Two projects that share the three files above, and load them in another order, read each other's JSON: default,
  compact and the bare `A | B`, for both rows of `b.ts`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: one fixed member order from the id text (approved 2027-01-01)

Nothing in the repo is edited. All figures come from a throwaway trial build of the resolver (outside the repo) at 67014bf, unless a line says "not run". main has moved since (#1000 is in): I rebase first.

Words used. **Number**: the member index in the JSON. **Try order**: the order generated code tests members in (`SafeUnionChildren`). **Id text**: the full text a type id is hashed from, before hashing.

### Up front
- **Open point for the owner.** Choice 1: only the JSON follows the fixed order. Choice 2: the member order everything reads follows it. **I recommend choice 2.** Both plans are the same up to one step.
- **Seeded mocks: choice 1 changes none. Choice 2 changes them once** (32 test pins in run-types `test/suites`, all mocks).
- "The number" is really THREE things. All three must be fixed: the member index, the index inside one merged property, and **the slot order of a compact merged object**. The todo misses the third: bare `A | B` in compact is hit for BOTH rows of `b.ts`, not only the last one.
- **Load order is not the only cause.** One file, same imports, still wrong today (ran on main's binary):
```ts
interface A {next?: U; a: Date}
interface B {next?: U; a: string; z: Date}
type U = A | B;
// server encodes only U:          {"a":[1,"1970..."]}
// client encodes B first, then U: {"a":[0,"1970..."]}  -> server reads a text, no error. Same type id.
```
  Why: the try order is computed while B is still half built (no properties yet), so "more specific first" answers differently. Same symptom and same cure, so it is in this plan.

### 1. Goal
Same type id means same JSON numbers, in every build. Done when: the todo's list, plus the recursive case above.

### 2. Size
`complex`, kept: breaks JSON of some unions, crosses compiler, JSON families, schema, mocks, docs.

### 3. Change
**The key.** Members are sorted by their id text, and each run of digits is compared as one number.
- Kind comes first (it opens the text): string, number, boolean, bigint, undefined, null, literals, arrays, classes, objects, Date.
- Digits as numbers keeps `1 | 2 | 10` in that order, and string (5) before Date (2001). With plain text compare 63 keyed unions change instead of 23.
- **Why two builds agree:** a union's id is the sorted join of its members' id texts. Same union id = same set of texts = same sorted list. No file path, interface or alias name, load order, cache or hash is in the key. The short hash is not used: it is salted by the mion version.

| case | what the key does |
|---|---|
| recursive | the id text is already made the same from any entry point; it is known before the node is built |
| generics | resolved members are compared, type parameter names are not in the text |
| classes, enums | their name IS in the id text, so it is in the key. Two classes of one name: told apart by content. Same name and content: one id, one member. Renaming a class changes its type id too |
| literals, templates | by value / by text, in the id |
| formats, params | in the id, parameters in a fixed order |
| null, undefined, booleans | by kind |
| two members, one id | both get the first number, same in both builds |
| differs only in what the id leaves out (key order, interface name) | same id, so the same |
| override on one side only | the union's type id differs too, so no promise |
| member over 64K of text | the text becomes a digest: still equal in both builds, only the place looks random. Longest in our suites: 6,905 characters |

**Stability when a type is edited** (179 unions whose JSON shows numbers, 7,160 random edits; share of edits that moved ANOTHER member's number):

| scheme | add an optional property | add a required property |
|---|---|---|
| hash order | 37% | not measured |
| id text as it is | 5.8% | about the same as below |
| optional properties last, number = place in try order | 2.4 to 2.5% | 8.1% |
| **optional properties last, number = place in the sorted list** | **0.6 to 0.8%** | **6.7%** |

- So: in an object's id text the optional members go last (the `?` mark moves to the front of the member's text). Small change; ids already change with each version.
- I found no more stable order that stays short. Adding a union member still shifts the later ones, as today.
- An edit inside a nested type is in the key too, so it can move numbers.

**Steps, each left green:**
1. `typeid/typeid.go` (`memberID`): mark of an optional member to the front. 4 tests that pin id text are updated.
2. `runtype/serialize.go` + new small `runtype/union_order.go`: one compare function, one sort.
3. `runtype/union_safeorder.go`: compute the try order and the discriminators when the outermost type is complete, not half way through a recursive one (a pending list on the cache). Trial did not include this step. The JSON is right without it, but the generated code, and maybe the member that wins, would still depend on what was built first. If it turns out bigger than a few lines I tell you after the first step.
4. `typefunctions/union_flat_layout.go`: number = place among the members that reach the JSON, in the sorted list. A merged property's candidate gets an `Index` field. Compact slots follow the sorted list. Seven places use the loop position as index today and read `Index` instead: `parse_union.go:75`, `json_wire_type.go:330`, `union_flat.go:209` and `:459`, `json_prepare_clone.go:1240`, `union_dropped_key.go:214`, `json_schema_doc.go:75`.
5. The `clash:` special case goes: its only reason was to keep today's numbers. The id prefix, `IsClash` and its 4 uses are deleted.
6. Disk cache version: next free number at merge time.
7. Docs, release note, tests.

**Where the two choices differ:** choice 2 sorts `node.Children` itself. Choice 1 leaves `Children` alone and keeps the sorted list in one extra slot of the node (all reference walks, the disk record and the coverage tests must know it: 7 Go tests asked for it in the trial). So choice 1 is MORE code.

**Who reads the member order today.** "Checker" = TypeScript's own order.

| place | follows today | choice 1 | choice 2 |
|---|---|---|---|
| number, keyed and compact | try order | fixed | fixed |
| index inside a merged property | try order | fixed | fixed |
| compact slot order | try order | fixed | fixed |
| decoder | reads the number; bare members by JSON kind, in try order | numbers fixed | all fixed |
| validate, validation errors | checker | same as today | fixed. Same yes/no; the order of "no member fits" details can move |
| which member wins when a value fits two (encode, strip, unknown keys) | try order: more specific first, ties in checker order | ties still per build | ties fixed |
| mocks: `unionIndex`, seeded draws, options per member | checker | same as today | change once, then the same in every build |
| JSON schema `anyOf` order | checker | same as today (the index const inside follows the JSON) | fixed |
| `mion convert` | prints in checker order; its own equality check sorts by itself | same as today | printed order of some unions moves, same meaning |
| `mion api-types` | source text | none | none |
| reflection `children` / `safeUnionChildren` | checker / try order | same as today | fixed |
| type id | sorted already | step 1 and 5 only | step 1 and 5 only |
| typed output (wire types) | checker and try order | numbers fixed | fixed |
| docs examples | numbers in printed JSON | 6 unions of private-examples and router change | same + `unionIndex` text |

**Why choice 2:** it is the owner's rule (same type, same result everywhere). With choice 1 two builds still mock, describe and, on a tie, pick differently. It is one order, less code, and breaks once. Cost: seeded mocks, `unionIndex`, `children` and `anyOf` order may change, once. Against it: `unionIndex: 0` no longer means what TypeScript lists first. But that was never source order either, and it can change today with an import.

**Does "more specific first" survive?** Yes. The try order is still computed by the same code, only its input list is fixed. 10 real unions (shown in try order; "numbers" = today -> after, for members in the "today" column's order; none = not in the JSON):

| union (suite) | try order today | try order after | numbers |
|---|---|---|---|
| `null \| undefined \| string` | null, undefined, string | string, undefined, null | 0,1,2 -> 2,1,0 |
| bigint mix | undefined, string, number, bigint, Date | string, number, bigint, undefined, Date | 0,1,2,3,4 -> 3,0,1,2,4 |
| LargeClassUnion | classA, classB, classC | classA, classC, classB | 0,1,2 -> 0,2,1 |
| ClassOrObjUnion | `{b}`, TagItem | TagItem, `{b}` | 0,1 -> 1,0 |
| DateRecordUnion | `{isTypeError,type}`, `Record<string,Date>` | same | 0,1 -> 1,0 |
| `Order \| RpcError` (example) | Order, RpcError | RpcError, Order | 0,1 -> 1,0 |
| SubWrapNamedV | `{v: Date}`, `{v: bigint}` | `{v: bigint}`, `{v: Date}` | inside `v`: 0,1 -> 1,0 |
| arrays | string[], number[], Date[], boolean[] | string[], number[], boolean[], Date[] | 0,1,2,3 -> 0,1,3,2 |
| `{id} \| {id,name} \| {value}` | `{id}`, `{id,name}`, `{value}` | `{id,name}`, `{id}`, `{value}` | none |
| NestedObject | `{kind:'a'}`, `{f,kind:'b'}` | `{f,kind:'b'}`, `{kind:'a'}` | none |

Row 9 shows a gap of today's "more specific first": it compares property TYPES, and two strings count as one, so `{id,name}` is not seen as richer. The fixed order happens to put it first. I do not touch that rule.

**The todo's example.** Each side in its own process, both directions, 32 cases: **today 4 right, 28 wrong. After: 32 right, with either choice.**

| type, mode | today: client / server write | today, read by the other side | after, both write |
|---|---|---|---|
| `b.ts {qty: bigint}`, L, `A[]` | `[1,[{"at":..}]]` / `[0,..]` | throws `expected string at $[1][0].qty, got undefined` | `[0,[{"at":..}]]` |
| same, L, `B[]` | `[0,[{"qty":"5"}]]` / `[1,..]` | throws | `[1,[{"qty":"5"}]]` |
| same, L compact, `A[]` | `[1,[[..]]]` / `[0,..]` | throws `expected bigint at $[1][0][0], got string` | `[0,[[..]]]` |
| same, L compact, `B[]` | `[0,[["5"]]]` / `[1,..]` | no error, `qty` is undefined | `[1,[["5"]]]` |
| same, `A \| B` | `{"at":..}` | right | same as today |
| same, `A \| B` compact | `[0,"1970.."]` / `["1970..",0]` | no error, `at` is undefined | `["1970..",0]`, `[0,"5"]` |
| `b.ts {at: string}`, L, keyed and compact | `[1,..]` / `[0,..]` | no error, Date read as text, text as a bad Date | `[0,..]` for A, `[1,..]` for B |
| same, `A \| B` | `{"at":[1,..]}` / `{"at":[0,..]}` | no error, wrong | `{"at":[0,..]}`, `{"at":[1,"hello"]}` |
| same, `A \| B` compact | `[[1,..]]` / `[[0,..]]` | no error, wrong | `[[0,..]]`, `[[1,"hello"]]` |

Load order both ways round was covered by reading in both directions; the swap of roles (server with the extra import) goes in the real test.

**How many unions change JSON** (distinct unions of run-types tests, router, client, private-examples; the examples project had type errors in my run, so its list may miss a few):

| | unions | JSON shows an order | JSON changes | JSON unchanged |
|---|---|---|---|---|
| keyed | 411 | 128 | 23 (18 member, 5 per property) | 94% |
| compact | 182 | 120 | 25 (9 member, 4 per property, 13 slots) | 86% |

Try order changes (choice 2 only): 90 keyed, 41 compact, no JSON effect by itself.

### 4. Reuse and new
Reuse: id texts (`cache.byID`), `finalizeUnion`, `FlatLayout`, existing round trip and mock helpers.
New:
- file `union_order.go` with the compare and the sort. `sort.Strings` cannot put 2 before 10, or string before Date.
- `Index` field on a merged property's candidate: today the loop position is the number, now they differ.
- a pending list on the cache for step 3.
- choice 1 only: one extra slot on the union node.
No new kind walk, flag, diagnostic, layer or public API. Removed: the `clash:` code. With choice 2 the disk record's member order check is no longer needed for the numbers; I keep it, removing it is a clean-up nobody asked for.

### 5. History
- #995, #996 (case types as text), #999 (never members, added the `clash:` prefix), #1000 (enum members) touched the same files. None tried to fix the order.
- The member order in the disk record was a fix for one build against its own old cache. It holds, but cannot help two builds.
- This holds because the order comes from the same text the type id is made of.
- **Two follow-up todos** (unknown claims a Date, merged property drops a key): they change WHICH member is picked, in `union_member_pick.go` (`pickGuard`, `mayTakeValueOf`, `mayAccept`). I do not touch that file. Shared files: `union_flat.go`, `union_flat_layout.go`, `json_prepare_clone.go`, and only the lines writing an index. The number being apart from the try order helps them: they can change the try order without moving a number.

### 6. Risks
| risk | check |
|---|---|
| JSON break, on purpose | `!` commit, release note, output-compare on main's own tests: every changed group explained |
| a later change to the id text moves numbers silently | pinned Go test: one union per kind pair with its order, saying it pins JSON |
| generated code slower | none expected: same code, other numbers. Generated folder of run-types 8,270,693 -> 8,270,183 bytes. Benches not run |
| build slower | run-types compile, 2 runs each: today 18.8 / 19.0 s, choice 1 18.9 / 18.6 s, choice 2 19.0 / 18.6 s: no difference |
| native differs from Node | both read the same number from the same layout; native suites below. Not run yet |
| step 3 changes the "circular" answers or discriminators | existing recursive suites + the case above |
| a pinned number moved by hand hides a bug | each updated pin is checked against the table above |

Test results of the trial: run-types `features` 3,176 pass, 6 fail, all JSON pins (`compactWireForm` 3, `neverMember` 1, `unionNeedsDiscriminator` 1, `wireTypesEveryNodeJs` 1). Choice 2 adds the 32 mock pins and 2 cases of `cache-disk.test.ts` (swapped members; cause not yet looked at, the trial also ran with the disk cache off). Router and client: no failure. Go: 7 fail for steps 1 and 5 (pinned id text), 2 disk drift and 3 mock order tests for choice 2. 7 more complain only about the trial's extra slot, and 4 because the trial runs outside the repo.
Not run: type-level tests, native suites, behaviour-compare, output-compare.

### 7. Tests
- **Two builds** (run-types `test/features`, real `mion compile`): the three files with two load orders, both rows of `b.ts`, default, compact, bare, both directions, roles swapped. **Each side in its own Node process**: in one process they share functions through the type id and the bug hides. Plus the recursive case and a stored JSON case.
- Go, both `getRunTypeId` shapes as pairs: same order for swapped imports, for swapped entry into a recursive type; the pinned order table (kinds, literals 1/2/10, classes, enums, formats, null/undefined).
- Node numbers: a class union, a merged property, compact slots, schema pairs agree with the encoder.
- Native: `unionNeedsDiscriminator`, `compactWireForm`, `neverMember`, `jsonSchemaUnionWire`, `unionDecodeAgree`, `encoderWireAgreement`, `dataonly-union-drop`, `indexSigUnionDispatch`, `circular`, `unionUnknownKeys`; choice 2 also `mockDraws`, `mockContexts`. One at a time. New tests join them where scriptc allows.
- Updated pins: the lists above. Nothing skipped or moved.

### 8. Docs
- JSON round trip guide, "Union Encoding": what the number means. It stays the same while the members stay the same, whatever the imports, file names or interface names. It can change when a member is added or edited, so update client and server together.
- JSON schema guide, existing row on member indexes: same, one line.
- Choice 2: mocking guide, row `unionIndex`: the order is mion's fixed one, not the one written.
- CHANGELOG, breaking: stored JSON with numbers must be converted BEFORE the update (read with the old version, write with the new one, or store it in another form); client and server update together; choice 2: seeded mocks change once. No version mark, no old reader.
- Site run and looked at; docs-simplifier and comments-simplifier passes, own commits.

### 9. Fuzzing
Yes, cheap. One Go fuzz: take a random set of union members from the existing type generator, put them in several files, build twice with shuffled import order and shuffled first use, and compare the emitted JSON code and type ids. No Node needed, so it is fast. Plus a handful of seeds in the two process test that really encode and decode. Rules first, as the skill asks.

### 10. Questions
1. **Owner:** choice 1 (only the JSON) or choice 2 (the order everything reads)? Recommended: **2**.
2. Optional properties last in the id text (step 1): OK? Recommended: yes. It cuts moved numbers from 5.8% to under 1% and is only free in this release.
3. **Another bug, NOT in this todo, same release.** Two types of one shape with another key order share one id, and the first one seen sets the compact slots:
```ts
interface X {a: string; b: string}
interface Y {b: string; a: string}
// client also encodes Y, before X:  X {a:'1', b:'2'} -> ["2","1"]
// server knows only X:              reads {a:'2', b:'1'}. No error, same type id.
```
   Ran on main's binary. The fix (compact slots in a fixed key order) changes compact JSON of nearly every object, so it must ship in the SAME breaking release. I do not build it. Recommended: own todo and PR, before the release. It also reaches compact merged unions: my fix orders the members there, but the order of one member's own keys still has this bug.

### 11. Finish
Limits users read in the guide: numbers hold while the type holds; a class or enum rename counts as a change. Gate: lint, format, suites touched, PR with `pre-publish-e2e`, `behaviour-change` if the compare job shows only intended changes, `website`. `final-size`, `git mv` the spec to `docs/done/`, updated to what shipped.
