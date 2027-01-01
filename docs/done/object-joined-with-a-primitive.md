---
type: fix
spec: guidelines
size: complex
final-size: complex
status: ready
created: 2026-12-31
---

# An object joined with a number or a text loses the object

## Size

`complex`: a new build error, and a rule that tells a brand from an object. Breaking.

Final size: `complex`, as planned.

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

## Plan: one brand rule (approved 2026-12-31)

Built with the other todo of the same pull request.

### Change

1. `typeid/joined_object.go`: the brand rule and the refusal. The id, the node and the error all use it.
2. `resolver/joined_objects.go`: reports the code `data-object-joined-with-primitive`, once per joined type.
3. `resolver/format_site_checks.go`: a list whose `contains` has no value is `format-invalid-params`.

### The brand rule: one function, asked by the id and by the node; the error is what it returned
Brand = every member is named `__…`, or keyed by a symbol, or holds only literal values (unions of literals, `undefined`, `null`). No index signature, not callable. `boolean` is not a literal.
- **Brand (ran):** `{readonly __brand:'Id'}`, `{}`, `Record<never,never>`, `{tag?:'x'}`, `{kind:'a'|'b'}`, `{isId:true}`, `{dbIndex:true}`, `{__opaque__:string}`, ts-brand, zod 3 and 4, type-fest `Tagged`, io-ts, valibot, ts-essentials.
- **Refused by the owner's exact words, though real libraries write it (Q1):** effect 4 (`'~effect/Brand': {Id:'Id'}`), `{unit?: ['kg']}`, `Record<string, never>`, arktype (`' brand': [t, id]`), `{brand: string}`.
- **Refused:** `{a:string}`, `{a:never}`, `Date`, `Map`, lists, functions, `Object`, `Record<string,unknown>`, `{length:number}`, `{__brand:'x'; a:string}`, `TF.Email & {a:string}`.
Message (ran): "`{ a: string; }` is joined with `number`: no value is both". `boolean` and enums, which TypeScript splits into one part per value, give one message.
A symbol-keyed mion format is a brand by the same rule, no special case.

### Every join in the repo the rule would refuse
Method: 37 tsconfigs read by the compiler (28,100 joins: packages, examples, drizzle packages and example app, bench app, e2e consumers), plus a log of the Go tests, plus a text search of test strings, docs and skills.
- Packages' own source, examples, drizzle code, website: **none**.
- `number & {unit?: ['kg']}`, only in tests: `scriptcStrictFastPath.test.ts:293`, `transform-modes.test.ts:511`, `metastrip_rows.go:11-12`, `metastrip/fuzz_test.go:29-30`, `metastrip_test.go:85-86`, `batchcompile/metastrip_test.go:33`, `metastrip_agreement_test.go:137`, `convert/printdecl_plain_test.go:37`. Fine if Q1 is yes.
- `number & {brand: string}`: `typed_emit_soak_test.go:64,80`.
- `{x?: number}` on a primitive: `metastrip_agreement_test.go:135-136`, `metastrip_test.go:214`.
- `string|number & Readonly<{id: string} …>`: `metastrip_agreement_test.go:60`, `tuplemerge_test.go:217,228`.
- `number & {owner: A}`: `longid_test.go:456`.
- Fuzz: `typeGen.ts:1594` joins a random object with `string`/`number`. It must join a brand instead.
- Third-party types only (nobody validates them): vitest's `string & Record<string, never>` hints and coverage reporter, TypeScript's `_isResolvedConfigFileName: never`.

### Joins that keep working (ran, no message)
`TF.Email & {__brand}`, `string & {}`, `(string & {}) | 'a'`, `` `id-${string}` & string ``, `` `id-${string}` & 'id-1' ``, a function `& {__b: 1}`. An object with a structural brand has no primitive, so it is never asked.

### Where it is reported
Ran for the collection mistakes, same road for joins: root, property (`a`: …), union member, inside a list deeper down, library generic (`Page<string>`), a type only a function parameter reaches, `getRunTypeId`. Joins ran at root, in a property and in a union. One message per call, prefixed with the member's name.

### What TypeScript already makes `never`
`string & number`, `string & object`, `null & {…}`, `undefined & {…}` arrive as `never`; nothing is left to name. At the root `createValidateFn` says nothing; in a property there is the existing warning `validate-non-data-property-dropped` (a is `never`). Unchanged. `{a; kind:'x'} & {kind:'y'}` is another task, about objects with a `never` member.

## What shipped

- The owner's rule was widened: literal values may also sit in objects and tuples of literals, and
  `Record<string, never>` is a brand. So effect 4 and `number & {unit?: ['kg']}` build. `{brand: string}` and arktype
  are refused. `literalDepth = 0` in `joined_object.go` turns the wider reading off.
- No error where mion drops the member anyway: a method, a symbol key, a function member, a `Promise`.
- `({a: string} | {b: string}) & string` gives one message, as written, not one per union part.
- `string & {length: 3}` counts as a brand and is not checked. The docs say so.
- A tuple merge keeps its rule: `[{a: string}] & [number]` is `never`, like `[string] & [number]`, with no join error.
