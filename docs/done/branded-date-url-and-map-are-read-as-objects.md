---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2027-01-01
---

# A brand on `Date`, `URL`, `Map` or `Temporal` turns it into a plain object

## Size

`complex`: these types get another id and other functions, in every family. Final: `complex`.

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
- RegExp, Promise and the binary types stay not data, whatever object is joined to them, without a join error. Beside a
  data built-in (`Date & RegExp`) it is the join error.
- A brand with an optional key (`{__b?: 1}`) is a brand like a required one. A format on a branded date stays and is
  checked.
- A literal key the built-in has (`string[] & {length: 3}`, `string[] & {0: 'a'}`) is a brand and not checked, the rule
  text already has.
- `Error` and `Blob` stay as they are: `Error & {code: 'ENOENT'}` is data.
- `Map<K, V> & ReadonlyMap<K, W>`: the `Map` when its items fit the readonly one, else an error. A `Set` and a list too.
- The walks whose answer the members of a brand could change skip it and nothing else (`WalkSkipBrand`).
- `JSONShape` of a branded list is the list's JSON. Of a branded tuple it is `unknown[]`: TypeScript gives no items there.
- `DataOnly` keeps a branded Map, Set, list or tuple as written, its items too. The type budgets it costs are a reviewed
  exception.
- A branded `URL` works natively with `target: 'scriptc'`, which drops the brand from the code scriptc reads.

## Release notes

A brand on a `Date`, `URL`, `Map`, `Set`, `Temporal` type, list or tuple is now read as on a `string`: the value is checked
as the built-in, the brand is not. Its type id changes. `DataOnly` and a decoder's return type keep a branded `Map`, `Set`,
list or tuple as you wrote it, so a method on its items stays in the type though the decoder drops it.

Any other object joined with one of these, and two of these joined, is a build error now
(`data-object-joined-with-builtin`). By default that stops only joins with a mion format, the others were errors already:

| Before | Write |
| --- | --- |
| `TF.Date<{min: 'now'}> & {name: string}` | `{date: TF.Date<{min: 'now'}>; name: string}` |
| `TF.FormattedMap<Map<string, number>, {minItems: 1}> & {note: string}` | `{map: TF.FormattedMap<…>; note: string}` |
| `TF.FormattedMap<Map<string, number>, {minItems: 1}> & ReadonlyMap<string, string>` | the one Map you mean |

With `onlyDataTypes: false` these built too:

| Before | Write |
| --- | --- |
| `Map<K, V> & {go(): void}` | `Map<K, V>`, and the function outside the type |
| `string[] & {total: number}` | `{items: string[]; total: number}` |
| `Date & SubDate`, a type that extends `Date` | `{date: Date; name: string}`, its own members beside the date |
| `string[] & number[]` | `(string & number)[]`, or the one list you mean |
