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
export interface Item {at: Date}
// b.ts
export interface Item {qty: bigint}
// shared.ts
import type {Item as A} from './a.js';
import type {Item as B} from './b.js';
export type L = A[] | B[];
```

The server imports only `shared.ts`. The client imports `b.ts` first, then `shared.ts`. The client sends an `A[]`:

| what                                            | result on the server                                              |
| ----------------------------------------------- | ----------------------------------------------------------------- |
| JSON `[1,[{"at":"1970-01-01T00:00:00.000Z"}]]`  | throws `expected string at $[1][0].qty, got undefined`            |
| compact `[1,[["1970-01-01T00:00:00.000Z"]]]`    | throws `expected bigint at $[1][0][0], got string`                |
| same, with `b.ts` as `Item {at: string}`        | **no error**: `at` comes back as a text, where a `Date` was sent  |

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
  once: this change, the texts read as `unknown` today (`Uppercase<string>`), and a union member with an `unknown`
  property ship in the same release.

## Direction

The options:

| option                                                                      | what it gives                                                  | cost                                                                             |
| --------------------------------------------------------------------------- | -------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| a. One fixed order, taken from the members' content, for every index sent   | same type id, same numbers, always                             | breaks stored JSON and older peers of many unions                                |
| b. The fixed order only for ties (same name or no name, different files)    | cures the example, breaks fewer unions                         | two spellings of one type (another name, one id) can still differ                |
| c. Send something stable for the member instead of its place                | does not depend on any order                                   | longer JSON, breaks every indexed union                                          |
| d. Put the member order in the type id                                      | a mismatch can be seen, where ids are compared                 | good data is still refused; one type gets several ids                            |
| e. A build warning for two members with the same name from different files   | the user can rename one                                        | nothing is cured, and a warning on correct code                                  |

Decided: **a**. It is the only one that makes "same type id" mean "same JSON". It leaves the format's shape as it is:
only the numbers change.

Still open, show the owner with the plan:

- Whether only the number in the JSON follows the fixed order, or the member order everything reads. The second also
  moves seeded mocks, `unionIndex`, and which member wins when a value fits two.
- How a stored value or an older peer is handled: refused, or read by a version mark.

The fixed order must not depend on file paths, names or the cache. The implementer plans the details.

## Limits

- Until it is built, the way round is to give the two types different names.
- JSON already stored with the old numbers cannot be told from the new one, unless the design adds a mark.

## Docs

The JSON round trip guide, existing part on unions, and the JSON schema guide, existing row on unions sent with member
indexes: say what the number means and when it stays the same. The release notes name the break.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The owner saw the two open points in the plan.
- Two projects that share the three files above, and load them in another order, read each other's JSON: default,
  compact and the bare `A | B`, for both rows of `b.ts`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
