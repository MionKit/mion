---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# Leftovers in the mock tests, the fuzz lanes and a lint script

## Size

`medium`: test and script changes only.

## Order

After the breaking release (owner, 2026-12-31).

## Intent

Eleven small gaps, none changes what a user gets.

## Context

Checked on `main`, 2026-12-30.

1. **Go tests that read generated code as text.** Two mock test files and at least ten more use regular expressions or
   a text search, which `AGENTS.md` forbids. Read the code tree instead, all files together.
2. **`lint:directives` from the root** calls a good `@mion-downgrade-error` on a Temporal limit unused: it uses the root
   tsconfig, which has no Temporal. Give the script the package's tsconfig.
3. **Close fuzz seeds repeat each other.** Two runs with entry seeds 100 and 101 share 700 of 700 seeds. Fix the seed
   mixer and redo the pinned seeds.
4. **Two stale comments:** the numbers in `builderCost.compile.test.ts`, and the one above `foldBrands` in the tuple
   merge test.
5. **Fuzz with `values`.** The lanes only pass an empty `values`. Add random ones in the normal mock lane, checked by
   the validator and by "the value asked for is in the result". No second mock maker.
6. **Fuzz at the depth limit.** Nothing checks that a type that holds itself, and has a finite value, never throws
   there: `interface Tree {next?: Tree}` with `{mock: {maxMockRecursion: 1}}`. One rule in the same lane.
7. **The behaviour check never sees `NaN` or `Infinity` in a value that is right otherwise**, such as `{i: {n: NaN}}`. It
   said "same" when `numberMode` started to work in nested types (2026-12-31). Put them at one place of a valid value.
8. **Eleven `plantNonData` tests fail on `main`** with `vitest --config test/fuzz/vitest.fuzz-unit.config.ts` (seen
   2027-01-01). Find out why no CI lane shows it, fix them and run them in a lane.
9. **The behaviour check runs in UTC**, so it said "same" when dates without an offset changed from local time to UTC
   (2027-01-01). Run it in a zone that is not UTC, and with a half hour offset.
10. **The behaviour check ran out of memory once in CI** (2027-01-01, #1005): 1516 of 1536 MB after 403 s, in
    `functions` mode at type `t37`, seed `68a365dbeabe0a0617192ef26003a336`. Eleven runs of that seed did not repeat it
    (308 MB at most), and base and head use the same. `t37` takes 340 of the 360 seconds, and its values print as
    texts of up to 10 MB. Hash them in pieces, and save a memory snapshot near the limit.
11. **The `types` fuzz lane fails on entry seed 11 by luck** (2027-01-02): "with rules of 100: expected 9 to be ≥ 10".
    Nothing is wrong in the types drawn. Draw until the count is met, or lower it with the chance worked out.

## Direction

One commit each. A bug the better fuzz lanes find gets its own fix. The implementer plans the details.

## Docs

Docs: none, because nothing a user sees changes.

## Done when

- No mock test reads generated code as text.
- Two close entry seeds share no seed.
- Both new fuzz rules ran in a long run with no failure left.
- The behaviour check, run between the commits before and after the `numberMode` fix, reports the change.
- No single type takes most of the time of the behaviour check.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
