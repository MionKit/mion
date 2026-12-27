---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# Two objects that share a list or a Map member cannot be joined

## Size

`complex`: a join rule for two more kinds, in both twins that read a joined type.

## Intent

Joining objects is normal TypeScript, and most joins work. When both sides have the same member as a list or a Map, the
build fails although values fit.

## Context

Run on `main`, 2026-12-27:

```ts
type T = {a: TF.Email[]} & {a: string[]}; // build error, `{a: ['a@b.com']}` fits
type U = {a: {b: string}[]} & {a: {c: number}[]}; // build error, `{a: [{b: 'x', c: 1}]}` fits
type V = {a: Map<string, TF.Email>} & {a: Map<string, string>}; // build error
```

- The message is `data-only-types-non-data` with `validate-symbol-key-dropped`. It talks about symbols the user never
  wrote: the build reads the join as an object with the methods of a list.
- 18 of 24 joins of objects and unions work in validate, mocks, JSON and the JSON schema: plain members, nested objects,
  optional with required, dates, records, unions with objects, unions with unions. Joins of two tuples are merged already
  (`typeid/tuplemerge.go`).

## Direction

A list joined with a list is a list of the joined items, a Map and a Set the same. Where that costs too much, a clear error
that names the member. The implementer plans the details.

## Tests

The three types above and the 18 that work, as shared validation cases: joined objects and unions have few tests today.

## Docs

Docs: none, unless a kind stays refused. Then one line on the page of supported types.

## Done when

- The three types build and check both sides, or are refused with a message that names the member.
