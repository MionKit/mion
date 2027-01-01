---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Format rules that can never run are accepted without a word

## Size

`medium`: two build checks. Breaking for the types they refuse.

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
