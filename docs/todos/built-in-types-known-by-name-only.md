---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-01
---

# A user's own `Promise`, `Temporal`, `URL` or `ArrayBuffer` is read as the built-in one

## Size

`complex`: some types get another id and other functions, so it is breaking for them. The code is small.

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
