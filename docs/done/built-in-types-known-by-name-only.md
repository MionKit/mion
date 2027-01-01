---
type: fix
spec: guidelines
size: complex
status: done
final-size: complex
created: 2027-01-01
---

# A user's own `Promise`, `Temporal`, `URL` or `ArrayBuffer` is read as the built-in one

## Size

`complex`: some types get another id and other functions, so it is breaking for them. The code is small.

Final: `complex`, as expected.

## Order

Part of the one breaking release, after `own-type-named-map-or-set`. Row 1 is a crash, so build this soon.

## Intent

The type decides, never its name alone (owner, 2026-12-31).

## Context

Found while planning the own `Map` types, 2027-01-01, run on `main` unless it says "from the code":

| #   | type                                                          | today                                                        |
| --- | ------------------------------------------------------------- | ------------------------------------------------------------ |
| 1   | own `interface Promise {k: string}`, no type argument         | the compiler crashes (`GetTypeArguments`)                    |
| 2   | own generic `Promise<T>` or `PromiseLike<T>`                  | "not data" error                                             |
| 3   | own `namespace Temporal {…PlainDate…}`                        | read as the built-in date                                    |
| 4   | `class URL` exported by a package                             | read as the built-in one                                     |
| 5   | a class that extends an own `ArrayBuffer`                     | dropped as binary data                                       |
| 6   | a user file named `lib.x.d.ts`                                | its types count as built-in, an optional key is lost in JSON |
| 7   | router rule `"Error"` (`routerrules/rules.go`, from the code) | decides only if a lint rule speaks                           |

`own-type-named-map-or-set` adds the right question to `NativeClassName`: is it the global type of that name, and does a
`.d.ts` declare it?

## Direction

Ask that one question everywhere a built-in is known by name: one function, no second copy. Row 7 only if the same
question fits. The implementer plans the details.

## Docs

None.

## Done when

- Each row is read by its shape, for a class and an interface, through both call shapes, with a test that fails on
  `main`.
- Ids and generated code of the real built-ins stay byte for byte.
- The release notes name the change.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: one question, asked everywhere (approved 2027-01-01)

Decided at approval:

- `typeid.IsGlobalBuiltIn`: the global symbol of that name, and a `.d.ts` declares it. `Map`, `Date`, `Promise`,
  `PromiseLike`, the binary types, `URL` and the router rule `"Error"` all ask it.
- An imported Temporal polyfill stays a Temporal type: its `[Symbol.toStringTag]` must equal the type's own name
  (`'Temporal.PlainDate'` on `PlainDate`). Another package's `Temporal` follows its members.
- `URL` also counts when module `node:url` or `url` exports it.
- The "no Temporal lib" build error stays silent for a module's own `Temporal` namespace: one function, was two copies.
  A global stub (`type PlainDate = any` in `declare global`) still gets it.
- An own `Promise` whose `then` returns another instance of itself gets the error any other name gets
  (`marker-self-instantiating-generic`).
- Row 6 asks the compiler whether a lib declares the member (`typeid.DeclaredInLib`), not the file name: a replaced lib
  (`@typescript/lib-dom`) keeps its guarded members, whatever its file is called.
- `declare global` in a `.ts` that adds a member to a built-in stays as it was.
- No cache version bump: an own type gets a new id, and no id gets another body.

### Release notes

Breaking, for these types only:

- Your own or a package's `Promise`, `PromiseLike`, `Temporal.*`, `URL`, `ArrayBuffer` (and the other binary types) or
  `Error` is read by its members. It was read as the built-in one, or crashed the build.
- A `URL` class imported from another package is that package's class.
- A Temporal polyfill must tag its types: `@js-temporal/polyfill` 0.5 and `temporal-polyfill` 1.0 do, the old
  `@js-temporal/polyfill` 0.1.0 does not, and its types are now read by their members.
- A `Temporal` type that only a `.ts` file of yours declares globally is read by its members too, as `Map` already was.
- A file of yours named like a TypeScript lib (`lib.x.d.ts`) no longer counts as one: an optional key that is a getter
  stays in the JSON. A lib replaced through `libReplacement` counts, whatever its file name.
- `Temporal.PlainDate` written as `any` in a package's own namespace is an `any` like any other: no build error.
- An own generic `Promise` whose `then` returns a new instance of itself is a build error, like any type that does so.

### Tests

Go: own types static and reflected, merges, the ids of the real types pinned, all 8 Temporal types imported from a
polyfill (root, union, optional, format), no tag and wrong tag, a replaced lib under both file names, the Temporal
build error in the scan and the converter, the router rule. JS: `features/ownNatives`.
