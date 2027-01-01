---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-01
---

# A class that extends `Map` or `Set` loses its items in JSON

## Size

`complex`: a new answer for a whole kind of class, breaking for the code that has one.

## Order

Part of the one breaking release, after `own-type-named-map-or-set`.

## Intent

What mion cannot honour is a build error, never silently ignored (owner, 2026-12-31).

## Context

Run on `main`, 2027-01-01:

```ts
class Prices extends Map<string, Date> {}
// JSON of a Prices with one item: {"size":1}. The item is gone, no error.
```

mion reads the class as an object with the property `size`. Its methods are dropped, as for every class.

## Direction

Two ways, show the owner both with the plan:

| way                                             | for          | against                                         |
| ----------------------------------------------- | ------------ | ----------------------------------------------- |
| a. a build error that says to use a plain `Map` | small, clear | such a class can never be sent                  |
| b. read it as a `Map` whose class is `Prices`   | it works     | larger: own properties, the class to build back |

Found later, 2027-01-01, same family: `class L<K> extends Array<string> {k!: K}` reads `L<number>` as `number[]`, as the first
type argument is taken for the item type. `class B extends Promise<string> {j = ''}` is read as an object, with no error.

Recommended: **a**, like the other types that hold data mion cannot read. Same question for a class that extends
`Array`, `Date`, `Promise` or a typed array: run each first, and list what happens today.

## Docs

The collections page: one line.

## Done when

- No class that extends a built-in loses data without an error, each pinned through both call shapes.
- The release notes name the new error.
- The simplify-docs and simplify-comments passes ran, each as its own commit.
