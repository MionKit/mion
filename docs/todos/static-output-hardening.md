---
type: fix
spec: guidelines
status: ready
created: 2026-12-04
---

# Static output: test it suite by suite, fix what breaks, keep it lean

## Intent

Static builds (`emitMode: 'static'`) write plain typed functions for scriptc. Only a hand-picked table and
random types test them, and random types on new seeds still find bugs. The step-by-step suites that built the
normal functions (atomic, arrays, objects, recursive, unions, ...) never run in static mode: static refuses the
harness wrapper they call through, so `tsconfig.static.json` leaves `test/suites` out.

## Known failures (current main)

- `p0 is not defined`: moving code into a helper reads the object key in `{p0: v.p0}` as the outer variable
  `p0`, adds a `p0` parameter, and calls it with a name that does not exist. Typed emit fuzz seeds 0x1
  (167444770), 0xdeadbeef (3093853567), 0x5eed (3651192581), 0x13579 (1924176965). Shows as SE6 crash and
  SE3 TS2304 / TS6133.
- The `isRegex` string format's helper `_is_ecma_regex` is written in the old untyped form: `any` and `try` in a
  static module (SE1, `_rt/Qd_9GJQlOC.ts`).
- SE9, seed 0x1 (1237871733): a type marked `mixedKeys` also reports `internal-kind-not-compilable`.

## Direction

- Run the existing suites in static mode one category at a time, in dependency order: atomic, arrays,
  objects / interfaces, recursive, unions, then the rest. Fix a category before starting the next. The suites
  stay the single list of types, no copies. The implementer picks how static mode reaches them.
- Each check: static functions give the same result as the normal build (validate verdict, errors, encoded
  document, decoded value), and the static files pass strict tsc and the SE1 shape scan.
- Fix every failure found, each with a pinned test, the three above included. A type static refuses is
  listed with its code, never skipped silently.
- Helpers (format checks and other pure functions) reached in static mode get a typed form, no `any`.
  Whether `try` is allowed is decided by a scriptc run, not assumed.
- Lean output: check what a static build writes per type and drop anything no requested function needs. The
  PR lists each generated file kind (type, wire type, each function, helpers) and what it is for, for the
  user's review.

## Docs

None, unless user-visible behavior changes.

## Done when

- Every category's suite runs in static mode and matches the normal build; refused types show their code.
- The seeds above and the SE1 / SE9 cases pass, pinned as fixed tests.
- The PR lists what each generated static file is for.
- `pnpm test`, `pnpm run lint` green.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan (approved 2026-12-04)

- Harness `test/suites/static/`: each suite source file is read with the TS parser, kept to its static-family thunks
  (`validate`, `getValidationErrors`, `cloneEncoder`, `cloneDecoder`) and data, scanned by a static resolver client,
  each site mapped back to its case. Per case, against the same case's normal thunks: verdict + errors on the
  samples, encoder document (static `{i, v}` / `{k, v}` read as tuples), decoded value. Per file: SE1 scan + strict
  tsc over the written files, and a lean check (every file reached from a root, every export used).
- Refused cases: pinned table per file, case → code, each its own test asserting that code.
- Order: atomic, arrays (+ tuples), objects (+ records), recursive, unions, then the rest of validation +
  serialization and format-validation / format-serialization.
- `p0`: the walker tracks the outer locals a moved block reads, no text guess on object keys.
- `try` allowed in `pf/` helper modules only, proven by a scriptc 0.4.17 run (100% static, same answers as Node),
  pinned in the opt-in scriptc test. Every helper a suite reaches gets a typed form, `_is_ecma_regex` included.
- SE9 mixedKeys + `internal-kind-not-compilable`: root cause, Go test, pinned seed.
- PR lists each generated file kind with a trimmed real example.
