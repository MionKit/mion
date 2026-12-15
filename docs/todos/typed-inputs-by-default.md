---
type: feature
spec: guidelines
size: complex
status: ready
created: 2026-12-14
---

# Typed inputs by default for generated functions

## Size

Complex: a breaking change to the input type of several generated function families, Go emitters and TS API.
The investigation step may resize it (`must-split` per family).

## Intent

The owner sees no benefit left in generated functions taking `unknown` input. A caller holding an untyped value can
pass it as `any` (`value as any`). Not `as unknown as T`: under scriptc a cast to `T` can convert, or break, before
the value reaches the function; `any` stays dynamic up to the call. Today it is the other way around:
`unknown` is the default and typed input is opt-in (`typedInput: true` on validators). Under scriptc an `unknown`
input costs a dynamic conversion at every call (SC6107 in strict builds; about 50x slower on a flat struct when
`typedInput` was added), and every test feeding untyped values pays it in its strict pin.

Make typed inputs the default (possibly the only form), with a cast at the few call sites that start from
untyped data.

**Decided (owner, 2026-12-15): generated code has no `any` or `unknown`, inputs included.** The investigation
below decides how, not whether. The one hard constraint stays: untrusted input still gets full structural checks
on every target. If a family truly cannot take a typed input under scriptc, that is a scriptc bug with a repro in
the upstream bug reports list, not a reason to keep `unknown`.

## Direction

The implementer plans the details. The investigation step first, covering:

- Two things are tied together today and must be judged apart:
  - the **parameter type**: `(value: unknown)` vs `(value: T)`;
  - **what is checked**: `typedInput: true` checks only `TF.*` formats and bounds, and skips the structural checks.
    The validation page says "Never use it for untrusted input". A typed-by-default validator still has to check
    structure on untrusted input, or validation of a request body loses its point.
- List every generated function that takes untyped input today, from the scriptc page's list
  (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, "Generated code that takes untyped
  values"): validators, validation errors, parse, JSON parse / decode / restore, remove unknown keys, prepare /
  encode, JSON schema, format transforms, pure functions. For each: what its input really is (a typed `T`, a wire
  value, untrusted data), and whether a typed parameter fits.
- Validators' main job is untrusted input (a request body in the router, `createStandardSchema`). Check how
  `rpc-router`, `client` and `createStandardSchema` call them, and what a `T`-typed parameter would mean there
  (a type guard `value is T` taking `T` proves nothing to TypeScript).
- Node-side cost and gain: does a typed parameter change anything off scriptc, or only types?
- A wrong value typed `any` still type-checks against a `T` parameter, and on Node the function's own checks still
  run. Under scriptc the `any` is converted into `T`'s native layout before the body runs. Find out, with a strict
  build, what that conversion does on a mismatch (missing field, wrong field type, extra field, wrong top-level
  kind): throws, aborts, or fills defaults. If the validator can no longer see the bad shape, a typed validator is
  unsafe for untrusted input under scriptc. Compare `as any` with `as unknown as T` at the call site.
- Evidence found while adding object-wire class rows: the generated JSON restore entry takes `(v: unknown)` and
  casts `v as C_<id>` / `W_<id>`. scriptc cannot adopt an `unknown` into an object wire statically, so every
  restore of an object wire is dynamic (`dyn.adoptable`, SC6107) in every program, not only in tests. A string wire
  casts statically. The strict pins counted as "typed restore of untyped JSON" in the wire suites may be this same
  generated entry: check. The entry is the generic typed delegate (`typed_delegate.go`, rendered from `module.go`)
  for every typed wire, not class code.
- Measured by hand-patching the four entries of two object-wire classes to take `(v: C_<id>)` / `(v: W_<id>)`:
  SC6107 dropped by exactly 4, and nothing moved to the decoder, the runner or a bridge. The catch: the entry's
  `try { w = v as C_ } catch` is what turns scriptc's shape TypeError into the library's parse error
  (`utl.invalidShape`, pinned by `parseFailureFromScriptc.test.ts`). With a typed parameter a wrong shape fails
  before the body runs, so typed entries need the shape error raised where the untyped value enters (the generated
  decoder, or the caller) to keep the same error on every target.
- Tests: how many cases pass deliberately wrong values today, and how they would read with a cast.
- Option `typedInput` itself (`createRTFunctions.ts` `ValidateOptions`, `fnHash.ts`): keep, flip the default, or
  drop.
- Breaking-change scope and release note if the default flips.

Then, before any build: a findings section in this todo per generated function, with evidence from call sites
and a scriptc strict build of one validator both ways, and the typed form for each (flip the default, or typed
only), with how untrusted input keeps its structural checks. It goes to the owner as the plan.

## Docs

The validation page (options table, `typedInput` row), the native scriptc page (typed-input section and the list of
functions taking untyped values), the typed-validation benchmark page. Breaking → `!` commit with a release note.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Generated functions take typed input by default, untrusted input still gets full structural checks,
  call sites and tests cast where they start from untyped data, docs updated, `final-size` written.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
