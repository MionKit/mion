---
type: chore
spec: guidelines
size: feature
status: ready
created: 2026-12-23
---

# Optimise the generated code

## Size

`feature`: about 110 small cases in the Go emitters of the type functions, too many for one PR. One PR per part below.

## Intent

The code the Go resolver generates for each type (validate, parse, prepare, restore and so on) was moved from joined
strings to a tree of code nodes. Every step of that move kept the output byte for byte the same, so odd output and
clumsy node shapes were kept on purpose and written down. The move is done. Now take the cases of the list: less code
shipped per type, fewer checks and allocations at run time, less work per build, simpler emitters.

## Context

- One factory tree per function. The tree is printed once as JS and once as TypeScript; a type is a node of its own, so
  it is in the TypeScript print alone. Every decision is taken on nodes: nothing reads printed code back, and that rule
  stays.
- **The output may change here.** The owner's words on the list: it holds "every shortcut taken only to keep the output
  byte for byte the same", odd output and node design compromises alike, and in this work "the tests, not the output
  comparison, are the safety net". Part 0 adds that net first: a check that runs the base and head generated functions on the same
  values and fails on any difference in results. `pnpm miondevx core output-compare` still helps: its diff shows what a part changed,
  and the PR explains it.
- Two kinds of cases: generated output kept as is (an extra `;`, an unused local, two checks that could be one), and node
  design shortcuts (a helper shaped to reproduce the old text, work compiled and then dropped).
- The label in front of an entry (`5a1`, `7d2`) says at which step of the move the case was noticed. It only groups
  entries that touch the same code. Names in an entry are the ones of that time: search for them, some may have moved.
- Some cases remove others: once every loop counter is named before the code inside the loop, four node design cases go.
- scriptc compiles the typed output to native code, and some odd shapes keep it on its fast path. A change to a type or a
  cast needs the scriptc suites, with no pinned count raised.

## Direction

The implementer plans each part. For each case: confirm it still exists, measure what it gains on real types, take it or
delete it from the list with a reason. Suggested order: the cases that make later ones simpler first.

## Parts

0. Same behaviour, old vs new: base and head generated functions run on the same values must give the same
   results; the safety net of every later part. `complex`. open. `part-0-same-behaviour-check.md`
1. Names first: loop counters, locals and hoisted functions named before the code that uses them. `complex`. open.
   `part-1-names-first.md`
2. Checks and loops that do nothing or run twice. `complex`. open. `part-2-checks-and-loops.md`
3. Fewer bytes: extra `;`, newlines, parentheses, locals read once, longer spellings. `complex`. open.
   `part-3-fewer-bytes.md`
3b. Drop unneeded spaces: no space and no `;` the parser does not need, after part 3. `complex`. open.
   `part-3b-drop-unneeded-spaces.md`
4. Functions built per call hoisted once, equal hoisted lines shared. `complex`. open.
   `part-4-hoist-per-call-functions.md`
5. Work compiled and then dropped is never compiled. `complex`. open. `part-5-never-compile-dropped-work.md`
6. Types said once: one cast, known types in the format helpers. `complex`. open. `part-6-types-said-once.md`
7. Nodes in place of what is left as text. `complex`. open. `part-7-nodes-for-text.md`

A part's todo lists its entries and deletes them here.

## The cases

Entry format: `- <label>: <output line or code site>; why: <what to change and what it would gain>.`

Every case now belongs to a part todo, taken or dropped there with its reason.

## Limits

- Which file a function or a type lands in does not change.
- How a pure function's id is made does not change.

## Docs

None expected, as behaviour stays the same. A page that shows a generated function gets its new output.

## Done when

- The list is empty: every case is taken, or deleted with its reason in the PR that decided it.
- The same-behaviour check (part 0) passes on every PR, or its differences are explained and accepted.
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised.
- Each PR shows the size and speed before and after on the types it changes, and its output diff is explained.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
