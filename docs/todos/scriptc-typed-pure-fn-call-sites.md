---
type: fix
spec: full-plan
status: ready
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

## Plan

1. **Typed pure-function export.** Give the pure-function entry a type that keeps the factory's signature without
   a conversion: for example a generic `PureFnEntry<Fn>` whose `createPureFn` returns `Fn`, written by
   `entryExport` with the factory's own type, or a separate `export type` alias of the factory's return type next
   to the entry. Probe each with a strict build; keep the one that adds no SC6001.
2. **Typed fetch.** `UsePureFn` (and the other three call sites above) emits the fetch typed from that export, in
   emitMode ts only (`tsAnn`), so the JS slot and every id stay the same.
3. **Callee parameter types.** Where the generator passes its own constants, match the helper's parameter type
   so no copy happens: type the generated key list as the helper expects, or widen the helper's parameter to
   `readonly (string | number)[]` if that removes the copy. Check each built-in a typed validator calls.
4. **Lower the pin.** Rerun `node scripts/core/scriptc-suites.mjs --strict` and the REALWORLD bench shard
   (`scripts/website/bench-data/scriptc-bench.mjs build-serialization`); lower each pin to what is left, and drop
   the reason comment on the strict suite pin once the 2 call-site findings are gone.

## Tests

- Go, `typefunctions`: a typed-input validator calling a format pure function renders a typed fetch in emitMode ts
  and the unchanged untyped fetch in the JS slot.
- Go, `entrymodules`: the typed pure-function export keeps the factory's signature (render test).
- `packages/run-types/test/features/scriptcStrictFastPath.test.ts`: no new case needed; its format and
  `checkUnknowns` cases must leave the dynamic list.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": drop the
line saying generated code calls each pure function untyped.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Helpers dynamic by design (the unknown-key checks, `uniqueItems`, canonical JSON, cycle detection): they read
  any value, so typing the call does not make them static.
- Child-type lookups (`utl.getRT<...>`), a separate piece of typed-output work.

## Done when

- Generated callers fetch pure functions typed under `target: 'scriptc'`, with no new SC6001.
- The strict suite pin drops by the 2 call-site findings; the bench shard pin does not rise.
- Go tests pass; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
