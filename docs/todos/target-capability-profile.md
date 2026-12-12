---
type: chore
spec: guidelines
status: ready
created: 2026-12-12
---

# Target capability profile and one registry of scriptc workarounds

## Intent

Emitters stop asking "is the target scriptc?". They ask about capabilities ("can compare a constructor
statically", "needs an unknown cast around `JSON.stringify` for this flow", "can compile a branded collection").
One profile per target answers them, decided once. Each capability that exists because of a scriptc limit names its
upstream bug, so the scriptc workarounds live in one registry. When a scriptc release fixes a bug, flipping one
entry removes the workaround everywhere, and the docs and test pins that depend on it can be checked.

Architectural refactor. Plain JS output stays byte-identical. Typed output stays identical unless a step says why.

## Why (evidence)

- `ctx.Scriptc()` is read at about 15 sites in 9 files (`class_serializer.go`, `emitter.go`, `json_prepare_clone.go`,
  `kinds.go`, `remove_unknown_keys.go`, `typed_wire.go`, `typed_wire_union.go`, `union_flat_layout.go`,
  `unique_key.go`, `unknownkeys_shared.go`); typed-mode checks at about 64 sites in 19 files. Each emitter decides
  alone what scriptc can do, and nothing records why the branch exists or when it can go.
- Scriptc workarounds are spread out with no single home: the `JSON.stringify` cast and its flow analysis
  (`scriptc_stringify.go`, `PlainStringifyIDs`), the `#collection-brand` package import, the `checkUnknowns`
  key-count fast path gate (`countFastPathN`), the class registration call-site rewrite, `scriptc-allow` comments
  in emitted code and in run-types sources (about 166 in 15 files), and more.
- The scriptc upstream bug list (`docs/todos/scriptc-upstream-bug-reports.md`) and the guide's "Waiting on scriptc
  Fixes" table list the bugs, but nothing ties an entry to the code that works around it.

## Direction

- Inventory every target or mode branch in `ts-go-runtypes/pkg` (`Scriptc()`, `Typed`, typed input, `fixedTuples`,
  emit mode) and every scriptc workaround in Go, run-types sources and package `imports`. For each: what it
  decides, why, and which upstream bug, if any.
- Design the profile: a Go type built once per compile from target and options, carried on the context, with one
  method per capability. A registry of workarounds, each with its upstream bug number, the capability it sets, and
  where its pins and docs lines are.
- Replace the branches with capability reads, family by family; byte-identical plain JS after each step.
- A check (Go test or script) that every registry entry matches a bug list entry and, if users can hit it, a line in
  the guide's "Waiting on scriptc Fixes" table, and the reverse.
- Mode combinations that cannot happen are rejected where the profile is built, not checked in emitters.
- Coordinate with the wire-shape model todo (scriptc-only wire choices are capabilities the model reads).

## Architectural decisions

Every design decision (capability names, where the profile lives, what stays a mode flag and what becomes a
capability, registry format) is sent to the orchestrator as it is taken, for the owner, and recorded in this spec.

## Done when

- No emitter reads the target directly; capabilities only.
- Every scriptc workaround is in the registry, tied to its bug entry and docs line, and the check runs in CI.
- Plain JS byte-identical; strict pins only go down.
- simplify-docs and simplify-comments passes, each its own commit.
