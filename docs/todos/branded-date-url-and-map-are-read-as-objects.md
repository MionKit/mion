---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-01
---

# A brand on `Date`, `URL`, `Map` or `Temporal` turns it into a plain object

## Size

`complex`: these types get another id and other functions, in every family.

## Order

Part of the one breaking release (owner, 2027-01-01), after `built-in-types-known-by-name-only`.

## Intent

The type decides, and every function follows it exactly (owner, 2026-12-31). A brand adds no rule: the value is still a
date.

## Context

Run on a build of 2026-12-27, and found again on `main` on 2027-01-01:

```ts
type T = {d: Date & {__b: 1}};
const value = {d: new Date(0)} as T;
createValidateFn<T>()(value); // false: a real date has no `__b`
createJsonEncoderFn<T>()(value); // '{"d":{}}': the date is gone
```

- With `onlyDataTypes` on, the build stops, but the message lists the methods of `Date` and says nothing of the brand.
- `string & {__b: 1}` and `number & {__b: 1}` are read as their base type, as they should.
- Seen for `Date`, `URL`, `Map` and the `Temporal` types. `Set`, `RegExp`, arrays and tuples: run them first.

## Direction

Read such a join as the built-in, the way a branded text is: the same test for what counts as a brand, no second copy.
What is no brand, such as `Date & {name: string}`, is a build error: no JSON can hold both.

Say in the plan what happens to a brand with an optional key, and to a format on a branded date.

## Docs

The page on brands: the types that can carry one.

## Done when

- Each built-in with a brand behaves as the built-in in every function, in a property, a list and a union, through both call
  shapes.
- A join that is no brand is a build error that names it.
- The release notes name the change.
- The simplify-docs and simplify-comments passes ran, each as its own commit.

## Plan: one split of a join, asked by both passes (approved 2027-01-01)

- `SplitBuiltins` beside `isBrand` ([joined_object.go](../../ts-go-runtypes/pkg/cachegen/runtype/typeid/joined_object.go))
  names the built-in of a join and what is joined to it. The id pass and the node pass both use it.
- Date, URL, Map, Set, Temporal, a list or a tuple with brands only: the built-in, the brands on `TypeMeta`, its own id.
  Anything else joined to one: a build error, `data-object-joined-with-builtin`.
- RegExp, Promise and the binary types stay not data, whatever is joined to them, without a join error.
- A literal key the built-in has (`string[] & {length: 3}`, `string[] & {0: 'a'}`) is a brand and not checked, the rule
  text already has.
- `Error` and `Blob` stay as they are: `Error & {code: 'ENOENT'}` is data.
- `Map<K, V> & ReadonlyMap<K, W>`: an error when the items differ, if the same helper can tell.
- `DataOnly` keeps a branded Map, Set, list or tuple as written. The type budgets it costs are a reviewed exception.
- Builds that are right today and become errors, each with a test row and a release note: `TF.Date<{min: 'now'}> &
  {name: string}`, `Date & SubDate`, `string[] & number[]`, and with `onlyDataTypes: false` a Map, Set or list joined
  with members (`Map<K, V> & {go(): void}`, `string[] & {total: number}`).
- Native: a branded `URL` builds but stops at run time in scriptc 0.5.1, a documented limit.
