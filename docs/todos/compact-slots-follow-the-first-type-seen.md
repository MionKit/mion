---
type: fix
spec: guidelines
size: complex
status: blocked
created: 2027-01-01
---

# Compact JSON writes an object's values in the key order of the first type seen

## Size

`complex`: the compact JSON of most objects changes, in the compiler, every compact family, the schema and the docs.

## Order

Blocked on the owner: it changes the compact JSON of nearly every object. If yes, it ships in the one breaking release,
after `client-and-server-number-union-members-differently`.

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

The places follow one fixed order, taken from the same text the id is made of. Plan how a new optional property moves the
places, and where the source order of the keys must stay (mocks, keyed JSON text, typed output). The implementer plans
the details.

## Docs

The JSON round trip guide, the part on compact: what sets the places and when they change. The release notes name the
break.

## Done when

- Two builds that read `X` and `Y` in another order read each other's compact JSON, tested in two processes.
- The release notes say what to do with stored compact JSON.
- The simplify-docs and simplify-comments passes ran, each as its own commit.
