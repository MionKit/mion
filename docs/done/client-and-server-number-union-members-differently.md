---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# A client and a server built apart can number the members of a union differently

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).

## Size

`complex` at least: it changes the JSON format of some unions, and crosses the compiler, every JSON family and the
mocks. It ended `complex`: about 190 lines added and 90 removed outside the tests, in every JSON family, the type ids and
the docs, with two breaks.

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

Open point for the owner: does only the number in the JSON follow the fixed order, or the member order everything reads?
Built: the second, as the plan recommends, in one commit of its own. The first needs more code and leaves mocks, schemas
and ties different between two builds.

Owner, 2026-12-31: JSON written with the old numbers is not supported. No version mark and no old reader. The release
notes say that stored JSON must be converted before the update, and that client and server update together.

The fixed order must not depend on file paths, interface or alias names, or the cache. Class
and enum names count: they are part of the type id.

## Limits

- The order of the keys inside one member is not fixed by this: compact slots still follow the first type seen of a shape.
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

## What shipped

Words used. **Number**: the member index in the JSON. **Try order**: the order generated code tests members in
(`SafeUnionChildren`). **Id text**: the full text a type id is hashed from, before hashing.

### The order

Members are sorted by their id text, and a run of digits is compared as one number: `2` before `10`.

- A union's id is the sorted join of the same texts. Same union id = same texts = same order, in every build. The short
  hash is not used: it is salted with the mion version.
- Kind comes first, as it opens the text: string, number, boolean, bigint, null, undefined, literals, classes, arrays,
  objects, Date.
- Optional members go last in an object's id text. Measured over 7,160 random edits: a new optional property moves
  another member's number in under 1% of them, against 5.8% before. A new required property: 6.7%.

| case                         | what the order does                                                                       |
| ---------------------------- | ----------------------------------------------------------------------------------------- |
| recursive                    | the id text is the same from any entry point                                              |
| classes, whole enums         | the name is in the id text: a rename can move numbers, and changes the type id too        |
| enum members in a union      | by value                                                                                  |
| literals, templates, formats | by value, text and parameters                                                             |
| two members of one id        | one number, one arm                                                                       |
| a member over 64K of text    | the text becomes a digest without a salt: equal in both builds, only its place looks random |

### Two causes, not one

Load order is the first. The second needs one file only:

```ts
interface A {
  next?: U;
  a: Date;
}
interface B {
  next?: U;
  a: string;
  z: Date;
}
type U = A | B;
// server encodes only U:          {"a":[1,"1970..."]}
// client encodes B first, then U: {"a":[0,"1970..."]}, the server reads a text, no error
```

The try order was computed while `B` was still half built. It is now computed once the outermost type is complete
(`openUnions` in `runtype/serialize.go`).

### Changes

- `runtype/union_order.go`: one compare and one sort of a union's `Children`.
- `typefunctions/union_flat_layout.go`: the number is apart from the try order, as `WireIndex` on `FlatAtomic`,
  `FlatObject` and `FlatPropCandidate`. Every writer and reader uses it. The slots of a compact merged object follow it too.
- `typeid/typeid.go`: the optional mark opens the member's text. The special id of clashing joins is gone:
  `{k: 'x'} & {k: 'y'}` has the id of `{k: never}`.
- `typefunctions/mock.go`: at the depth limit, `null` or `undefined` wins among equally short members. The new order had
  put a member that can fail first.
- Disk cache version 78. The disk record keeps its list of member ids as a second check.
- No change to "more specific first". It compares property types, so `{id: string; name: string}` is not seen as richer than
  `{id: string}`: both fit such a value before and after.

What follows the new order: numbers, merged properties, compact slots, `children`, `unionIndex`, seeded mocks, `anyOf`, and
which member wins when a value fits two equally.

### The example, after

Each side in its own process, both directions. Before: 4 of 32 reads right. After: 32.

| type, mode                 | both builds write                |
| -------------------------- | -------------------------------- |
| `{qty: bigint}`, `L`       | `A[]` is 0, `B[]` is 1           |
| `{qty: bigint}`, compact U | `["1970..",0]`, `[0,"5"]`        |
| `{at: string}`, `L`        | `B[]` (the text) is 0, `A[]` is 1 |
| `{at: string}`, `U`        | `{"at":[0,"hello"]}`, `{"at":[1,"1970.."]}` |
| `{at: string}`, compact U  | `[[0,"hello"]]`, `[[1,"1970.."]]` |

Of 411 keyed unions in the tests and examples, the JSON of 23 changes. Of 182 compact ones, 25.

### Tests

- `packages/devtools/test/union-two-builds.test.ts`: two real builds, each in its own Node process, both directions, every
  JSON strategy: both rows of `b.ts`, the recursive case, plain values, tuples and classes.
- `union_order_test.go` in `runtype` and in `compiler/resolver`: the compare is a total order, every entry into a recursive
  type gives one order, an edit in the dev server too, and a pinned table of orders with both call shapes.
- Fixed JSON texts are decoded in `jsonSchemaUnionWire.test.ts` and `unionNeedsDiscriminator.test.ts`.
- Fuzz lane `unionorder`: random types, all interfaces of one name, three builds each. Orders must be equal, and the
  generated code too. Two exceptions: the code of recursive types, where the member marked circular follows the first use, and
  the order of keys, which the test keeps fixed. It does not encode values: the planned seeds in the two process test were
  left out, as fixed cases cover each kind there.
