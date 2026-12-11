---
type: chore
spec: guidelines
status: ready
created: 2026-12-11
---

# Make RunTypes `parse` beat restore + validate on every shape

## Intent

`parse` fuses JSON decode and validation into one pass, so it should never be slower than the
two-pass `restoreFromJson` + `validate` it replaces. On the Blacksmith 8-vCPU ARM runner
(`miondevx bench parse`, node 26.14) it is only marginally ahead in mutate mode and slower on several
shapes; the RPC router now runs `parse` on every request, so these shapes cost every route that has them.

Valid input, ops/s ratio parse ÷ restore+validate (>1 = parse faster), geomean over 24 cases:
mutate 1.10x, clone 1.47x. Slow or flat in mutate:

| case | parse·mutate | restore+validate·mutate | ratio |
|---|---:|---:|---:|
| discriminated_json | 69M/s | 111M/s | 0.62 |
| record_numbers | 24M/s | 32M/s | 0.74 |
| product_page | 4M/s | 5M/s | 0.78 |
| extra_keys | 45M/s | 55M/s | 0.81 |
| nullable_object | 229M/s | 263M/s | 0.87 |
| blog_post | 23M/s | 24M/s | 0.95 |

Invalid input (fail-fast reject) is ~10% slower than restore+validate in both modes (geomean 0.89 mutate,
0.91 clone), worst on nullable_object (211k vs 354k/s clone), primitive_union (259k vs 352k/s),
nested (254k vs 340k/s) and discriminated_with_date (246k vs 309k/s).

Clone wins everywhere, so the gap is specific to the mutate emit and to the reject path.

## Direction

The implementer profiles and plans the details. Starting points:

- Compare the generated JS of `parse` (mutate and clone) against `restoreFromJson` + `validate` for
  each slow case above (`container/benchmarks/shared/parse-cases/`). Look for optimisations the
  restore/validate emitters already apply that the parse emitter does not: discriminant-first union
  dispatch, the record/index-signature loop shape, unknown-key handling (`extra_keys`), nullable
  short-circuits, hoisting, allocation of error/path state on the happy path.
- Emitters: `ts-go-runtypes/pkg/cachegen/typefunctions/parse.go`, `parse_union.go`,
  `parse_union_group.go` vs `json_restore.go`, `validate.go`, `validate_union_keys.go`, `union_flat*.go`.
- Reject path: check what `parse` builds before it throws (error objects, paths, closures) against what
  `validate` returns; fail-fast should cost no more than a boolean `validate`.
- The parse bench times each case for 50 ms in one round: before trusting a per-case delta, re-run the
  case with a longer `MION_VALIDATION_BENCH_TIME_MS` and `MION_VALIDATION_BENCH_CASE`, and confirm on
  the Blacksmith ARM runner (the `pr-bench-report` workflow runs the parse suite).
- Must keep: every parse correctness/fuzz suite green, error output identical to today.

## Docs

`container/website/content/03.benchmarks/03.runtypes/06.parse.md`: existing page; refresh any prose
that states how parse compares to restore + validate once the numbers move. The charts regenerate
from the deploy.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- parse·mutate ≥ restore+validate·mutate on every valid-input case (within noise on a long-window rerun),
  and the reject path no slower than restore+validate.
- Before/after numbers from the Blacksmith runner are in the PR description.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched
  source file, each committed on its own.
