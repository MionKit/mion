---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-01
---

# Types that extend or patch a built-in

## Size

`complex`: a new answer for a whole kind of type, in every function, breaking for the code that has one.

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
