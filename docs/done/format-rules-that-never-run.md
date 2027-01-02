---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2027-01-01
---

# Format rules that can never run are accepted without a word

## Size

`complex`: two build checks, each asking the format's own rules. Breaking for the types they refuse.

## Order

In the breaking release if it fits, as both give new build errors.

## Intent

What mion cannot honour is a build error, never silently ignored (owner, 2026-12-31).

## Context

Found while joining templates to formats and while moving rewrites into parse. Run on `main`, 2027-01-01.

**1. A format joined to a fixed value.** No function checks it, and its rewrite never runs:

```ts
type Short = 'abc' & TF.String<{maxLength: 2}>; // validate accepts 'abc', the JSON schema refuses everything
type Low = 'ABC' & TF.Lowercase; // never lowercased
type Small = 5 & TF.Number<{max: 3}>; // builds
```

**2. A rewrite beside a plain `string`.** The plain member takes every text, so the rewrite never runs:

```ts
type Name = TF.Lowercase | string;
```

## Direction

1. The value is known at build time: check it against the rules. It breaks one → build error that names the rule. A
   rewrite that would change it → the same error a template gives (`format-invalid-params`).
2. A build error that names both members. Say in the plan if other members that take every text, such as `unknown`, get
   it too, and if a rule without a rewrite (`TF.Email | string`) should.

The implementer plans the details.

## Docs

The string formats page, "Transformation Rules": one line for each error.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each example is a build error, through both call shapes. `'abc' & TF.String<{maxLength: 3}>` still builds.
- The release notes name both errors.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: two build errors at every call (approved 2027-01-02)

- Both use `format-invalid-params`, at every call site: nothing is cached on disk, so no cache version change.
- **Fixed value**: the build runs the format's own error check and rewrite on the value, in the JS engine that already
  checks samples. The rewrite changes it → one message about the rewrite. Else a rule refuses it → one message that
  names the rule. Never both for one value.
- One message for each value, also in an enum. More than 5 at one call → 5 and the number not listed.
- Not decided → builds, no message: no engine, out of time. A `now` limit is skipped.
- **Rewrite beside a plain member**: a union with a rewriting text, number or bigint member, and a plain one of the same
  kind. A user's `overrideFormatTransform` counts as a rewrite.
- Plain = accepts every value: no rule, and no `overrideValidate` of its own.
- `unknown` and `any`: TypeScript drops the format from such a union, nothing is left to check. `TF.Email | string`
  builds: nothing of it is a rewrite, and the plan does not widen the rule.
- Two rewrites together build: TypeScript forces them in `{id: TF.Uppercase; [key: string]: TF.Lowercase | TF.Uppercase}`.

## As built

- Only direct members of a union are compared. `{a: TF.Lowercase} | {a: string}` and `TF.Lowercase[] | string[]` still
  build, and their rewrite still never runs.
- A `now` limit is dropped and the other rules run: `'banana' & TF.StringDate<{format: 'ISO'; min: 'now'}>` is refused.
- A brand with a name of your own (`string & FormatBrand<'mine', {}>`) is a plain member: nothing checks it.
- The message names the property that holds the type. The errors of a template joined to a format now do too.
- A bigint or date limit is named without its value: ``breaks its `max` ``. A rule about one part names the part:
  ``breaks its `label minLength: 2` ``.
- A value the engine gives up on is tried once in a session, not at each scan.
- A pattern that does not compile, is unsafe or cannot be read has its usual error beside a fixed value too. Messages
  about samples are left out there: nothing uses the samples of a fixed value.
