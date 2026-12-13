---
type: feature
spec: guidelines
status: done
created: 2026-12-12
---

# `onlyDataTypes` compiler flag

## Intent

A new compiler option, `onlyDataTypes`. Default: on, unless that is too expensive (see Direction). When on, any type that holds a non-data type anywhere
(binary buffers and views, symbols, `RegExp`, functions, promises, at any depth, in any member, arm or item) passed
to a function that uses `DataOnly` for its input or output is reported, instead of being silently skipped. That is
every run-types function family (validate, validation errors, JSON encode / decode / parse, compact, unknown keys
...): check each and list any that does not. On by default; projects that hold non-data on purpose turn it off.

Level: dev-error (the build fails, generated code stays usable so the dev keeps working).

## Direction

- Default (owner): measure what default on costs before building it: how many tests, fixtures, examples, docs
  snippets and suite types in the repo hold non-data today (run the check in report-only mode over the suites) and
  what would have to change. Send the count and the list to the orchestrator for the owner. If it is not very
  expensive, default on; else default off and say why.
- Check first that no such option exists (none found by name on 2026-12-12: `onlyData`, `strictData`, `noNonData`).
- Same plumbing as `fixedTuples`: `packages/devtools/src/options.ts`, the tsconfig plugin keys
  (`tsconfig-plugin-keys.generated.ts`), the resolver options (`ts-go-runtypes/pkg/compiler/resolver/resolver.go`).
  Decide with the owner whether it salts type ids (it should not: it only adds diagnostics, generated code is the
  same).
- One diagnostic code per family (or one shared code), registered with `add-diagnostic`. The message names the
  user's type, the path to each non-data member (`a.b[]`, `c | arm 2`) and why it is not data, and says the flag
  is what refuses it.
- Reuse the non-data predicate from the non-data members todo (`docs/todos/non-data-members-skipped-root-throws.md`),
  which this todo follows: skipping and this check must agree on what is non-data.
- Docs: the option on the run-types config page and the DataOnly section of the guide.

## Done when

- The option exists in devtools options, tsconfig plugin and the Go resolver, with the default the owner approved.
- With it on, every family reports a type holding non-data at any depth; with it off, output and diagnostics are
  byte-identical to today. If default on: every repo type that tripped it is fixed or opts out, listed in the PR.
- Tests: Go per family and position; one e2e through the devtools option.
- simplify-docs and simplify-comments passes, each its own commit.

## What shipped (approved plan 2026-12-12, then the owner's DataOnly rule)

- Measured first (report-only hook over `pnpm test`, Go tests, private-examples, benchmarks): outside tests, one
  on-purpose invalid example (`eslint-rule-test.routes.ts`, `string | Error`); 231 run-types test sites and the type
  fuzz harness exercise non-data on purpose. Owner: default on, tests opt out per config with a reason.
- Option `onlyDataTypes` (devtools option, tsconfig key, CLI `--only-data-types[=false]`, `resolver.Options`), and
  on in the WASM playground, like a build.
  Not a type-id, fnHash or disk-fingerprint input: generated code is the same on or off.
- Hook on the resolver side, beside `mockSiteFormatDiagnostics`: every type-function call site's root type is walked
  by `reflection.NonDataPositions` (leaf rule `NonDataOf`); one `data-only-types-non-data` dev-error per site, naming
  the type and each path with its reason. No emitter change. A type reached twice is named once, at the first
  shallowest path, counting the rest (`{a: Cb; b: Cb}` lists `a.f` (a function, and 1 more path)).
- The walk reads DataOnly's slots kind by kind, not `EachRefSlot`: parent interfaces, type arguments, parameters and
  pattern-keyed values are no position DataOnly maps. `pkg/reflection/AGENTS.md` records it as the second exception.
- Counted (owner rule): exactly what `DataOnly<T>` drops or turns into `never`, pinned by compile cases in
  `dataonly.compile.test.ts` that `nondata_positions_test.go` mirrors row by row. That is a property, method (class or
  object type), index value, union arm, array / Set item, Map key / value or tuple slot holding non-data, a member
  typed `never`, a symbol key, a symbol index and `__proto__`, down to DataOnly's depth budget of 8. Not counted:
  the root (its own `*-non-data-root` code), statics, getters with data types, `never` items. Class serializer
  registration sites are skipped.
- Owner calls: platform classes (`Error`, `Blob`, everything Go marks `SubKindNonSerializable`) ARE reported. By
  design, not a DataOnly bug: DataOnly keeps unlisted classes by shape (an exclusion list would make type checking
  expensive), the emitter treats them as non-data, and anything DataOnly does not name as data counts as non-data.
  Private / protected members are NOT reported (not part of the type's public shape), though DataOnly drops them.
- The "holds non-data" predicate lives in one Go place, `reflection.NonDataPositions` (leaf rule
  `reflection.NonDataOf`), for `non-data-members-skipped-root-throws.md` to reuse.
- Findings anchor on the call's closing paren like every site finding, so a call the formatter wraps needs the
  file-level `/* @mion-expect-error data-only-types-non-data */` (docs example `remove-unknown-keys.ts`).
- Opt-outs: the four run-types vitest configs, the type fuzz harness client, the `mion compile --emit-mode ts` test
  project, the scriptc-suites lane (`tsconfig.scriptc.json`), the scriptc benchmark stage (`scriptc-bench.mjs`), the competitors/mion benchmark and its compile-time
  probe tsconfig (tsconfig `onlyDataTypes: false`; mion reads the plugin entry of the named tsconfig only, not its
  `extends`); per call `@mion-expect-error` on the
  private-examples invalid example, the 3 docs examples that show a skipped method, and the 4 devtools fixtures whose
  point is a skipped-method Info (downgrade-errors, oxlint e2e, eslint e2e, compile-cli), and the pre-publish e2e consumer caveats (`caveat.ts`
  in build-vite and smoke-esbuild, `shared/src/serialization-edge.ts`, `mion-consumer/lint/caveat.routes.ts`, the `Crate` route in `mion-api-types/libs/api/src/index.ts`). The devtools test
  `only-data-types-diagnostics.test.ts` sets the option on, unset and off end to end.
- Every family is checked, including those whose signature does not use `DataOnly` (validation errors, unknown keys,
  format transform, JSON schema, JSON encoder): each drops the same members.
