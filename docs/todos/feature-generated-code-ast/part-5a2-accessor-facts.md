---
type: chore
spec: full-plan
size: medium
status: open
created: 2026-12-20
---

# Part 5a2: accessor facts replace text checks on accessors

## Size

medium: one area (the typed walks and two Map arms in `typefunctions`), about 20 call sites and four small facts on
the accessor value the 5b1 pieces build. No new abstraction: it reads what they already record. It grows to `complex`
only if they leave holes in "the locals a node reads" (Blockers); then this part fills them at the sites it relies on.

## Status

Umbrella part 5a2 (phase B), split from 5a by the coordinator (decision C11, 2026-12-20). Waits for part 4, 5a1,
5c1, the two 5b1 pieces 5b1a and 5b1b (accessors become values: each value knows its text and the locals it reads)
and 5b2 (error paths on accessor values). Phase B order (C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e.
Must not run beside any 5b1 piece or 5b2 (same files: the typed walks,
`emitter.go`, the walker). The seams below follow the 5b1 value design ([part 5b1a](../../done/feature-generated-code-ast/part-5b1a-accessor-values-walker-validate-json.md)
and its sibling: "plain path = only argument / member / fixed-index steps; trailing `!` = outermost step is a
non-null view; binding use = tree walk for a value leaf whose locals include the name; `depValExpr` `]` = last step
is an index; `isSimpleIdentifier` = argument or local with no steps"); re-read the merged 5b1 pieces and 5b2 first
and adjust the names, not the design.

## Problem

After 5b1b the walker hands out accessor values (`v`, `v.a`, `el0`, `me0[1]`) that know their steps and the locals
they read. Six kinds of decisions still look at the printed text of an accessor or a child to learn what the emitter
already knew:

- **Is the local read?** (dead-binding checks) A container writes `const el0 = v[i0];` only when the child's code
  names `el0`. Today: `strings.Contains(prologue+expr, elVar)` in the typed wire walks (parse and typed restore), the
  same on a whole union arm (`bindBarePayload`, `bindArmPayload`), and the word-bounded `spellsIdentifier` on the
  Map key and value checks of validate and validation errors.
- **Is the expression a plain path?** `brandValue` (typed wire) casts a branded child with `x as T_id` when `x` matches
  the `plainPath` regex, else with TS-only parentheses `(x as T_id)`.
- **Is the accessor a bare name?** `isSimpleIdentifier`: the typed post-constraint step binds a non-name result to a
  `res` local; `bindUnionWire` binds a non-name union wire to `uw0`; the typed union prepare adds a TS-only `!` and
  cast to a non-name input.
- **Does the accessor end in `]`?** `depValExpr` (validate and validation errors under `typedInput`) adds a TS-only
  `!` after an indexed read, for `noUncheckedIndexedAccess`.
- **Does the accessor already end in a TS-only `!`?** The typed union prepare (`json_prepare_clone.go`) checks
  `TsText(v)` so it does not write `!!`.

Each reads generated text back, which the umbrella's end state forbids. Nobody notices a wrong answer until the
output is wrong: a dropped `const` that is read is a `ReferenceError` at run time; a kept one that is not read is a
dead local (and a `noUnusedLocals` failure in typed output).

Tiny example, typed parse of `undefined[]`: the child's expression is `undefined`, so today's check finds no `el0`
and writes no `const el0 = v[i0];`. Output must stay exactly that.

## Context

### How it works today (before the 5b1 pieces)

- Accessors are strings. A container allocates a local with `NextLocalVar("el")` (one counter per prefix per walk:
  `el0`, `el1`, … `el10`), compiles the child against it, then decides whether to bind it.
- The typed wire walks (shared by parse and typed restore, part 3e3 and 3c2) return a pair: prologue statements and
  an expression. The expression is a local name, the accessor it was given, `undefined`, a constructor call on the
  accessor (`BigInt(v)`, `new URL(v)`, `Temporal…from(v)`), a class handler call on a local, a loose-fallback local
  (`u0`), or a context function call (`ctxFn0(el0)`).
- TS-only text is wrapped in `tsMark` (`\x02…\x02`) inside the same string until phase C. In untyped walks `tsAnn`
  returns `""`, so no mark and no TS-only step exists there.
- The root accessor of every family is `v` (each emitter's first argument). A property step is written `.name` only
  when the name is a safe ASCII identifier (`reflection.IsSafeName`), else `['…']` with the name quoted.

### The sites (re-count on the rebased tree; numbers measured at `eff0b4c`)

| Decision | Sites |
| --- | --- |
| Local read, substring | typed wire: array restore, Set restore, tuple slot (default, optional, rest: shared tuple build), array parse, Set parse, Map parse key and value, index signature loop (10); typed union: `bindBarePayload`, `bindArmPayload` (2 helpers, 4 calls) |
| Local read, word-bounded | validate Map key and value, validation errors Map key and value (4, through `spellsIdentifier`) |
| Plain path | `brandValue` (1, the `plainPath` regex) |
| Bare name | post-constraint `res` binding, `bindUnionWire`, typed union prepare (3, `isSimpleIdentifier`) |
| Ends in `]` | `depValExpr` (1 function, 4 callers in validate, validation errors and the dep-call envelope) |
| Ends in TS-only `!` | typed union prepare (1, `TsText(v)`) |

Re-check: search the typed wire files, `validate.go`, `validationerrors.go`, `emitter.go` and `json_prepare_clone.go`
for `strings.Contains`, `spellsIdentifier`, `isSimpleIdentifier`, `plainPath`, `HasSuffix`. No Go test names any of
these helpers today.

### What 5b1 and 5b2 give this part (coordinator lines C15, C25, C31)

- 5b1a and 5b1b: accessors are values in every family, built by helpers for argument, member, index, local and unwrap.
  Each value knows its text and the locals it reads; context function parameters come from the value. Hoisted
  functions use 5c1's declaration and reference nodes.
- 5b2: error paths are built from the value's steps; loop emitters declare their loop variables.
- This part needs from the 5b1 pieces, by name or by an equivalent: (a) a value exposes its root and its steps, each
  step knowing its form (dot name, quoted key, index by a local, TS-only `!`, any cast or wrap); (b) every node can
  answer "the locals I read" by walking its children, counting every value spelled into it, TS-only spans included.
- Still missing for (a): `StepView` stands for `!`, casts and parentheses alike and keeps no wrapper text, so this part
  first adds a non-null step (or a fact saying which view it is).

### Decisions that bind this part

- Phase B rule: output byte for byte the same, proven by part 1's comparison tool after the final rebase (C10).
- C21 (coordinator, 2026-12-20): if a pin or the twin check ever disagrees, take the exact answer and name each
  changed output in the PR. This is the only accepted output change in this part.
- Owner's rule (2026-12-19): no regex or text search to read generated code. The exception is a quick check that
  decides whether to look, never what to write: none of these sites qualifies.
- C11: 5a2 = plain path, trailing `!`, binding-use checks replacing `strings.Contains(…, elVar)`, `spellsIdentifier`,
  the `depValExpr` `]` check, `isSimpleIdentifier`. After 5b2, not beside any 5b1 piece or 5b2. The identity compares
  (`expr == elVar`, child equals accessor) are 5a1's, not this part's.
- The umbrella's proof pattern for a replaced scanner (stated for 5c2): keep the old check in a test only while in
  review, assert it agrees everywhere, delete it before merge.
- Repo rules: a removed helper leaves no trace (no alias, no comment naming it).

### Rejected options

- **Count uses at build time** (a binding marks itself used when a value rooted at it is built). Code built and then
  dropped (a child compiled, then replaced by a dependency call, or a failed arm) would still count. A walk over the
  kept tree answers only for what is printed: the umbrella chose reference nodes for this reason.
- **Keep the substring answer for safety** (ask "does any local whose name contains `el1` get read"). It is a text
  rule on names with no meaning, and the proof below shows it never differs.
- **Check plainness on the value's printed text** with a smaller hand-written scanner instead of the regex. Still a
  text read of generated code.
- **Pass these facts down by hand** on the walker (rejected by the owner for the whole phase, 2026-12-19).

## Blockers

1. **The substring edge (coordinator's question).** `strings.Contains(prologue+expr, "el1")` is true when the text
   holds `el10`, a property `model1`, a string `'el1'` or a type id containing `el1`. An exact "reads `el1`" answer
   would then drop a `const el1 = …` that today's output writes.
   - Fact found: a false match needs a child whose code does not read its own input but still spells a longer name.
     Every child that reads its input makes both answers "yes". The children that do not read their input are fixed
     mion text with no other local and no user text: typed parse and typed restore of `undefined` / `void` return
     `undefined` (the only visitor arms returning an expression that ignores the accessor, with an empty prologue);
     a `never` Map key in validate is the constant `false`; in validation errors it reports without reading. A union
     arm that ignores its payload is `ur0 = undefined; break ul0;` or `return undefined;`. A dependency or context
     function call always passes the accessor (`ctxFn0(el0)`, `A_x(k0)`). Re-check: every `return` of the two typed
     visitors and their helpers, the validate and validation errors `never` arms.
   - So the exact answer equals today's on every reachable input. Proof in the build, three layers:
     1. **Pins first, on the old code.** Before switching, add Go tests that build the edges and assert the exact
        text, and run them green on the text version: an array, Set, tuple slot, Map key and value and index
        signature of `undefined` parsed and restored with ten `el` locals allocated earlier in the walk (so the
        child sits on `el1` beside `el10`…); a property named `model1` and a string literal `'el1'` next to an
        `undefined` child; a union `undefined | 'el1'` in both tagged and bare layouts; a validate and validation
        errors `Map<never, X>` and `Map<X, never>`. The same tests must pass unchanged after the switch.
     2. **Twin check in review.** While the PR is in review, each site also computes the old text answer (the old
        helpers moved into a test file) and a test-only hook fails on any disagreement; the full Go suite runs with
        it. Deleted before merge, as the umbrella prescribes for 5c2.
     3. **The comparison tool** over the whole corpus after the final rebase: a disagreement adds or drops a whole
        `const` line, so it cannot hide.
   - If a pin or the twin check ever disagrees, it means a reachable dead (or missing) binding. Decided (C21): take
     the exact answer (it only drops an unused local) and name each such output in the PR; update the pin to the
     exact answer in the same commit.

2. **Holes in "the locals a node reads" (the dangerous direction).** The tree answer is exact only if every place that
   spells a local is a value or a node built from one. Text that spells `el0` without carrying the value (a string
   helper such as a format check, `throwInvalidAt`, a hand-glued TS cast) would make the tree say "not read", drop the
   `const`, and ship a `ReferenceError`. Solution: start the build with the twin check of Blocker 1 in its "tree says
   no, text says yes" direction over the whole Go suite before switching any site. Every hole found is fixed where the
   text is built (the text piece carries the reads of the values spelled into it, the way the 5b1 pieces let a node
   carry them), never by widening the check. If a 5b1 piece already guarantees this with its own test, reuse that
   test. If the holes span more than the children of these sites, report to the coordinator before going on: it moves
   the size to `complex`.

3. **TS-only reads.** A local read only inside a TS-only span (a cast) is "read" today, in both outputs, since the
   text check sees the marks. The tree answer counts references inside TS-only spans too. Phase C (part 7) may
   revisit; this part keeps it.

4. **Plain path keeps today's odd answer on bracket keys.** The regex refuses a quoted key that holds `[` or `]`
   (`v['a]b']`), so `brandValue` writes `(v['a]b'] as T_id)` there and `v['a b'] as T_id` elsewhere. Both are valid
   TS; byte-identical output needs the same choice. Solution: a quoted-key step records, when it is built, whether
   the property name (user data, not generated text) holds a bracket; such a step is not plain. Rejected: dropping
   the parentheses (output change for no gain in phase B). Pin it with a typed parse of `{'a]b': Brand}`.

None other found. Checked: no Go test names the removed helpers; the root accessor is always `v`; dot steps are
always ASCII identifiers; untyped walks never hold a TS-only step, so the `!` facts cannot differ there.

## Design

### End state

The accessor value (5b1a) answers four facts from its steps, no text read:

- **bare name**: a root or local with no step (replaces `isSimpleIdentifier`).
- **plain path**: a name followed only by dot steps and quoted or index bracket steps, none a TS-only step, a cast or
  wrap, an optional chain, or a quoted key whose name holds a bracket (replaces `plainPath`). Any expression that is
  not an accessor value (a call, a constructor, a cast) is not plain; `undefined` and local result names are bare
  names, so plain, as the regex says today.
- **ends with a bracket step**: last printed step is `[…]`, index or quoted key (replaces `depValExpr`'s `]`
  check). A last TS-only `!` step means no.
- **ends with a TS-only `!`**: last step is the TS-only non-null (replaces the `TsText(v)` check). In an untyped walk
  that step does not exist.

A step that prints nothing in the current mode does not count for any fact, so each fact follows what is printed.

Every binding-use site asks the child's tree "do you read this local" (the 5b1 values' reads, walked over the prologue
node and the expression). The two union helpers take the arm node instead of its text. `spellsIdentifier` loses its
Map callers; its last caller (the type-ref scan) goes with 5c2, which deletes it.

Gone in this part: `plainPath`, `isSimpleIdentifier`, the `]` and `!` suffix checks, every
`strings.Contains(…, local)` on emitted code in the typed walks, the four `spellsIdentifier` calls in the Map arms.
Since the typed walk's expression is no longer read as text for these, 5a2 also finishes the pair's expression as a
value where the 5b1 pieces left it text (a call or constructor built from a value carries that value's reads).

### Stages

1. **Edge pins on the old code** (Blocker 1, layer 1) and the four plain-path pins (Blocker 4): green before any
   switch.
2. **Twin check** (test-only, in review): every site computes both answers; run the full Go suite; fix any read hole
   at its source (Blocker 2).
3. **Facts on the value**: add the four facts; switch `brandValue`, the post-constraint binding, `bindUnionWire`,
   the union prepare and `depValExpr`; delete `plainPath` and `isSimpleIdentifier`.
4. **Binding-use sites**: switch the ten typed wire sites, the two union helpers and the four Map arms to the tree
   answer.
5. **Clean up**: delete the twin check and the old helpers' test copies; comparison tool after the final rebase,
   every emit mode and target; no diff.

## Tests

Go unit tests in `typefunctions`:

- The edge pins of Blocker 1 (parse and typed restore; validate and validation errors Map arms), written in stage 1
  and unchanged after.
- Plain path: a branded child at a dot property, a quoted key, a quoted key with `]`, an indexed element, a hoisted
  child (call), and a `!`-narrowed optional member: exact typed text.
- `depValExpr`: `typedInput` validate of a Date in an array (`v[i0]!`), at a quoted key, and at an already narrowed
  accessor (no `!!`).
- Typed union prepare over a cast member read (`(v as T_p).next`): one `!`, never two.
- A table test of the four facts over values built with each 5b1a helper.
- The twin check runs in review only, then is deleted.

No marker API change, so no `getRunTypeId` pair. Byte-identical proof: part 1's comparison tool.

## Docs

None: generated output and user-facing behavior do not change, apart from any C21 change named in the PR.

## Fuzzing

None new: the comparison tool over the corpus plus the twin check is the oracle; the facts are total functions over
steps, pinned by a table.

## Out of scope

- Identity compares (`expr == elVar`, child equals accessor), statement ends, noop, guard apart from body: 5a1.
- Error paths and the throw builders: 5b2. Ctx fn parameters: 5b1a and 5b1b (values), 5b2 (their types from local
  kinds).
- `spellsIdentifier`'s last caller (type-ref scan) and the function itself: 5c2.
- Types on nodes, the TS-only spans as type fields, `TsText` / `tsMark` themselves: parts 6 to 8.

## Limits

- TS-only reads still count as reads (Blocker 3), so a typed and an untyped build bind the same locals, as today.
- The plain-path fact keeps parentheses around a quoted key holding a bracket (Blocker 4), as today.

## Done when

- No `strings.Contains` / `HasSuffix` / regex / `spellsIdentifier` / `isSimpleIdentifier` / `TsText` call decides any
  of the sites above; `plainPath` and `isSimpleIdentifier` are gone.
- The stage 1 pins pass unchanged before and after the switch, or each disagreement took the exact answer and is
  named in the PR (C21); the twin check is deleted.
- Part 1's comparison tool shows no byte changed, every emit mode and target, after the final rebase, apart from the
  C21 changes named in the PR.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
