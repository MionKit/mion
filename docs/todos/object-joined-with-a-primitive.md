---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-31
---

# An object joined with a number or a text loses the object

## Size

`complex`: a new build error, and a rule that tells a brand from an object. Breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

No value is an object and a number at once. The build must say so.

## Context

Each example was run on `main`, 2026-12-30.

```ts
type Plain = {a: string} & number; // validate(9) is true, validate({a: 'x'}) is false, no message
type Mixed = {a: TF.Number<{min: 5}>} & TF.Number<{min: 8}>; // the same: `a` is never looked at

TF.FormattedArray<string[], {contains: string} & {contains: number}>; // builds, and refuses every list
```

- Owner, 2026-12-27: this "should be never or fail compilation from mion, we can't mix and object with an atomic
  format".
- Owner, 2026-12-31: a build error. **What counts as a brand:** an object type whose members are all named `__…`, or
  keyed by a symbol, or hold only literal values. Anything else joined with a primitive is the error.
- `string & {readonly __brand: 'Id'}` must keep building, with the same type id.
- The list in the last line has no valid value. Only the mock says it: "no value can satisfy it".

## Direction

1. The build error names the object and the primitive.
2. The same change reports the list whose `contains` can never match, with the build's mark for impossible types.

The brand rule must be one function that the type id, the node and the error all ask. Check the examples, the tests and
the packages for joins it would refuse, and show the owner any real use. The implementer plans the details.

## Docs

The page on brands, or the validation guide if there is none: what counts as a brand. The diagnostics page.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The three examples are build errors, alone, in a property and in a union, through both call shapes.
- Every branded type in the suites builds, with the type id it has today.
- The release notes name the new error.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
