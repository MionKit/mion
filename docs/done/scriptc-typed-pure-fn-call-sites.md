---
type: fix
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: typed pure-function call sites

## Problem

Under `mion compile --target scriptc` a pure-function module ships its author's types, but every caller fetches it
untyped: `const <alias> = utl.getPureFn('<id>' as PureFnId)!` (`UsePureFn`,
`ts-go-runtypes/pkg/cachegen/typefunctions/emitter.go:350-357`). `getPureFn` defaults its generic to
`PureFunction`, `(...args: any[]) => any` (`packages/run-types/src/runtypes/rtUtils.ts:131`), so each call result is
`any` and the calling validator lands on scriptc's dynamic tier, however well typed the pure function is.

The strict suite shows it: in `features/scriptcStrictFastPath` the typed-input validator of a type with a
`TF.UUIDv4` and a `TF.StringDate` field, and the typed-input `checkUnknowns` validator, are both dynamic only
because of these calls (`logical` / `dynScalarEq` on the `any` result in `scriptc coverage --explain-dynamic`).
They are 2 of the suite's pinned SC6107 findings (`scripts/core/scriptc-suites.mjs`, `STRICT_SCRIPTC_SUITES`).

The same fetch appears in a pure function reaching another pure function (its lowered dependency, typed
`'<id>' as PureFnId` by `typedLowerings`, `ts-go-runtypes/pkg/cachegen/purefunctions/typedtext.go`), in the
override factory (`utl.usePureFn`, `typefunctions/override.go:79`) and in the circular-guard prologue
(`typefunctions/json_composite.go:316`).

### Background the implementer needs

- A generated module already imports each pure-function entry it depends on
  (`import {__rt_pf$2F_rt$2F<id>} from './pf/_rt/<id>.ts'`), so the callee's type is in reach at the call site.
- The entry is exported as `export const <name>: PureFnEntry={...}` (`entryExport`,
  `ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go:700-711`, `entryTypes`): the annotation erases the
  typed `createPureFn`, so `typeof <name>.createPureFn` says nothing.
- Probe on a kept strict-suite output: exporting the pure-function entry with `satisfies PureFnEntry` and fetching
  `utl.getPureFn<ReturnType<typeof <name>.createPureFn>>('<id>' as PureFnId)!` makes both validators static, but
  adds new SC6001 findings ("differs from Node", a conversion copies the value):
  - the entry literal converted to `PureFnEntry` where it is stored (`deps` lists, registration);
  - a generated `string[]` constant passed to a `StrNumber[]` parameter (`_hasUnknownKeysFromArray`'s `keys`,
    `packages/run-types/src/runtypes/pure-fns-utils.ts`).
- Pure-function ids hash the JS body only; types must never change an id.

## Plan (as built)

1. **Written signature, imported types.** A pure fn registered by `registerPureFn` / `registerPureFnFactory` must
   write a type on every parameter and on the return value of the fn it registers (a factory: the fn it returns), and
   every type those annotations name must be exported from the top level of its module. Otherwise the build fails
   on every target: `purefn-untyped-signature` (nothing written, or factory returns that differ) or
   `purefn-signature-type-not-exported` (a type not exported, declared inside the pure fn, an `import()` type, or a
   package type no `exports` entry reaches). `signatureOf` (purefunctions, `signature.go`) reads the written text
   and qualifies each named type as `T$<hash>.<Name>`; the module imports it with
   `import type * as T$<hash> from '<spec>'`, a project file by its path (relativized on write), a package type by
   the public subpath that exports it, read through its TypeScript source or else its `.d.ts` (`specifier.go`). A
   source file outside the project with no public entry (a monorepo's shared file) is imported by its path too. The
   alias hashes the specifier and its public entry. The module exports a same-name type beside the entry:
   `export type <binding> = (value: string, params: {version: string}) => boolean;`. The entry stays a plain
   `PureFnEntry`; a missing pure-fn stub exports `(...args: any[]) => any`. Typed-only text: the JS slot and every id
   stay the same. The override helpers and the rpc batch mapper are exempt (their type comes from the API they are
   passed to), and so are a user wrapper of the registrar and a pure fn in a `.js` file (no type syntax): they get a signature when one is written, no error when
   not. The `mion-pure-fns/` artifact rows carry `sig` and `typeImports` so a consumer types an installed package's
   pure fns too. The run-types built-ins write their wire params inline and import `CircularPath` from its public
   module.
2. **Typed fetch.** `pureFnFetch` (typefunctions) renders `utl.getPureFn<<binding>>('<id>' as PureFnId)` in emitMode
   ts only, for `UsePureFn` and the circular-guard prologue. The binding is `entrymodules.PureFnBinding(id)`, the
   name each dependent already imports. The JS slot and every id stay the same. Two fetches stay untyped on purpose:
   the override redirect calls the user's fn with every family argument, more than an override may declare; and a
   dependency fetched inside a pure fn keeps the `PureFunction` type it had in its own source, so author code that
   relied on it still checks.
3. **Callee parameter types.** `_hasUnknownKeysFromArray` / `_getUnknownKeysFromArray` take `keys: string[]`, the
   generated key lists' type, which removes the 6 copy findings. `readonly (string | number)[]` did not remove the
   copy; typing the generated list `(string | number)[]` would break `deserializeClass`, which shares it.
4. **Pins.** Strict suite `features/scriptcStrictFastPath` SC6107 14 -> 13 (its format validator);
   `features/inlineFactoryCalls`, `features/scriptcStrictClassSerializer` and the REALWORLD bench shard unchanged.

### Deviation: the checkUnknowns validator stays dynamic

Its remaining dynamic site is not a pure-fn call: the key-count fast path checks `v.constructor === Object`, which
scriptc 0.5.1 compares dynamically whatever the casts. The pin comment names it, and a follow-up todo in
`docs/todos/` carries the probe numbers (dropping the fast path under scriptc: SC6107 -3, SC6101 +1).

### Deviation: a written same-name signature type, not `satisfies`

The plan first exported `{...} satisfies PureFnEntry`, keeping the inferred factory type. A typed module must check
under the strictest consumer tsconfig (`isolatedDeclarations`, `declaration`): an inferred export type fails (TS9010).
So the module writes the signature, and imports the types it names from the module that exports them. Typing the
entry itself as `PureFnEntry<Sig>` was tried: a caller's deps list then holds entries of differing types, which
scriptc copies into one layout (SC6001 +1, SC6107 +2). A same-name type leaves the entries alike, and the caller's
value import of the entry brings the type with it.

### Deviation: a row or served pure fn whose types no public entry reaches stays untyped

An artifact row ships `sig` only when every type import is a public subpath of the row's own package or of
run-types: a consumer cannot import a package it does not depend on itself. Otherwise the consumer gets the row
untyped. A shipped row's aliases hash the public subpath alone, so it names no build path. Reading an installed package's `src` reports nothing either: a signature it cannot type leaves that pure fn
untyped. The package's own build already failed on the same signature, so this only hits a package built before the
rule.

### Deviation: the body type copier stays

Types the body names, not the signature, are still copied in body-local (`typedtext.go`); the
`purefn-too-many-copied-types` count includes the signature's types.

## Tests

- Go, `typefunctions`: a typed-input validator calling a format pure function renders a typed fetch in emitMode ts
  and the unchanged untyped fetch in the JS slot; the circular guard is typed, the override redirect is not.
- Go, `purefunctions` `signature_test.go`: the written signature per fn shape, the type imports, each refusal
  and its diagnostic, the wrapper exemption, and the key and JS slot unchanged by it.
- Go, `entrymodules`: one type import per module spec, the same-name type per pure fn and missing stub, none in the
  untyped render.
- Go, `resolver`: a project type source relativized to the module that imports it.
- Go, `purefnindex`: artifact rows ship a signature only with public imports, read it back, and a signed row without
  typed code still takes its typed body from the shipped `src`.
- Go, `purefunctions`: row tests for the signature reader's two walks.
- `typedPureFnModules` / `compile-cli-ts` / `typedEmitFuzz`: typed modules still check under the strictest tsconfig;
  `compile-cli-ts` now covers `--module-mode allSingle` too.
- `packages/run-types/test/features/scriptcStrictFastPath.test.ts`: no new case needed; its format case leaves the
  dynamic list.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, section "Compiler Limits": the line saying
  generated code calls each pure function untyped now names the one cause left, the `checkUnknowns` fast path.
- `container/website/content/02.runtypes/02.guide/09.pure-functions.md`, new section "Typing a Pure Function": the
  rule, both errors with their fix, the breaking change, and the exemption.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Helpers dynamic by design (the unknown-key checks, `uniqueItems`, canonical JSON, cycle detection): they read
  any value, so typing the call does not make them static.
- Child-type lookups (`utl.getRT<...>`), a separate piece of typed-output work.

## Done when

- Generated callers fetch pure functions typed under `target: 'scriptc'`, with no new SC6001.
- The strict suite pin drops by the call-site finding (1: see the deviation); the bench shard pin does not rise.
- Go tests pass; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
