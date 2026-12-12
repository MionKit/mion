---
type: feature
spec: guidelines
status: ready
created: 2026-12-12
---

# `onlyDataTypes` compiler flag

## Intent

A new compiler option, `onlyDataTypes`. Default: on, unless that is too expensive (see Direction). When on, any type that holds a non-data type anywhere
(binary buffers and views, symbols, `RegExp`, functions, promises, at any depth, in any member, arm or item) passed
to a function that uses `DataOnly` for its input or output is reported, instead of being silently skipped. That is
every run-types function family (validate, validation errors, JSON encode / decode / parse, compact, unknown keys
...): check each and list any that does not. Projects that want their API types to be pure data turn it on.

Level: the dev-error level from the dev-error todo once it exists (the build fails, generated code stays usable so
the dev keeps working); until then runtime-error.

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
