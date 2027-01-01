---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-01
---

# Compact JSON writes an object's values in the key order of the first type seen

## Size

`complex`: the compact JSON of most objects changes, in the compiler, every compact family, the schema and the docs.

## Order

Part of the one breaking release, after `client-and-server-number-union-members-differently`. It changes the compact JSON of
nearly every object.

Owner, 2027-01-01: two different type ids are two different types everywhere; one type id must behave the same everywhere.
`X` and `Y` below have one id, so this gets fixed.

## Intent

Same type, same result everywhere; the JSON format changes once (owner, 2026-12-31).

## Context

Found while planning the union order, 2027-01-01, run on `main`:

```ts
interface X {
  a: string;
  b: string;
}
interface Y {
  b: string;
  a: string;
}
// the client also encodes Y, before X: X {a: '1', b: '2'} is written as ["2","1"]
// the server knows only X, and reads {a: '2', b: '1'}: no error, same type id
```

- Compact JSON has no key names: a value's place says which key it is.
- `X` and `Y` have one id, so one function. The first one the build reads sets the places.
- Keyed JSON, the default, decodes by name and is right.
- The union order fix cures the place of union members, not the places inside one object.

## Direction

The places follow the sorted member texts the id is made of (`memberID` in `typeid/typeid.go`), the same order
`client-and-server-number-union-members-differently` gives the union members: required keys by name, then optional keys
by name.

- A new optional key moves only the optional keys with a later name. A new required key moves the later names and every
  optional one. Another type for a key moves nothing.
- Names sort by bytes, so `Z` comes before `a`.

Only the compact places change. The text order of keyed JSON, errors, mocks, schema and reflection also follows the first
type seen, but no value is swapped there, and the written order is what people expect to read. A seeded mock of `X` can
differ between two builds for this reason: say so in the plan.

The implementer plans the details.

## Docs

The JSON round trip guide, the part on compact: what sets the places and when they change. The release notes name the
break.

## Done when

- Two builds that read `X` and `Y` in another order read each other's compact JSON, tested in two processes.
- The release notes say what to do with stored compact JSON.
- The simplify-docs and simplify-comments passes ran, each as its own commit.
