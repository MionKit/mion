---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-20
---

# Generated code as nodes, part 5a2: facts about values

## Size

`medium`, and it stayed so: one area (the typed walks, the typed assertions and the four Map checks in
`typefunctions`), about 20 call sites and three small facts on a value.

## Status

Umbrella part 5a2 (phase B), split from 5a by the coordinator (decision C11, 2026-12-20). Phase B order (C37):
5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e. It reads the values built in
[part 5b1a](part-5b1a-accessor-values-walker-validate-json.md) and
[part 5b1b](part-5b1b-accessor-values-clone-parse-typed-wire.md), after
[part 5b2](part-5b2-error-paths.md).

## Todo check

Checked against main at 1c95a23 (error paths merged). Same scope, size and order. What differed from the plan as first
written:

- "Ends in `]`" is already a fact of the last step (`InBrackets`, set when the value is built). Only its tests are left.
- The regex also refuses a read from the end whose base has a bracket, `v[0][(v[0].length - 1)]`: brackets inside brackets.
  The direct read fact says no there too.
- The tree check already proves, in every family, that no text spells a local, so Blocker 2 has no hole left to fill.
- Old and new answers were compared at every site before the build, with a Go build overlay that stays out of the repo. They
  agree in 7,812 reads of the Go suite and 4,370 of the comparison corpus. No `!!` is built anywhere.
- Every value that takes a TypeScript-only `!` now gets it from the same helper, so none can take two: 12 places, not just
  the one that checked its text.

## Problem

After 5b1b the walker handed out accessor values (`v`, `v.a`, `el0`, `me0[1]`) that know their steps and the locals
they read. Five kinds of decisions still looked at the printed text of an accessor or a child to learn what the emitter
already knew (written as it was before this part):

- **Is the local read?** (dead-binding checks) A container writes `const el0 = v[i0];` only when the child's code
  names `el0`. The typed wire walks and the union arms ask the nodes since 5b2 (`codenode.ReadsLocal`). Left: the
  word-bounded `spellsIdentifier` on the Map key and value checks of validate and validation errors.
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

Tiny example, validate of `Map<never, X>`: the key check is `false`, so today's check finds no `k0` and writes no
`const k0 = …`. Output must stay exactly that.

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

### The sites (measured at `eff0b4c`)

| Decision | Sites |
| --- | --- |
| Local read, word-bounded | validate Map key and value, validation errors Map key and value (4, through `spellsIdentifier`) |
| Plain path | `brandValue` (1, the `plainPath` regex) |
| Bare name | post-constraint `res` binding, `bindUnionWire`, typed union prepare (3, `isSimpleIdentifier`) |
| Ends in `]` | `depValExpr` (1 function, 5 callers in validate, validation errors and the dep-call envelope) |
| Ends in TS-only `!` | typed union prepare (1, `TsText(v)`) |

### What 5b1 and 5b2 gave this part (coordinator lines C15, C25, C31)

- 5b1a and 5b1b: accessors are values in every family, built by helpers for argument, member, index, local and unwrap.
  Each value knows its text and the locals it reads; context function parameters come from the value. Hoisted
  functions use 5c1's declaration and reference nodes.
- 5b2: error paths are built from the value's steps; `codenode.ReadsLocal(node, local)` says a node's code reads a
  local; `brandValue` asks `plainPath` about an accessor leaf only, never about a print.
- This part needs from the 5b1 pieces, by name or by an equivalent: (a) a value exposes its root and its steps, each
  step knowing its form (dot name, quoted key, index by a local, TS-only `!`, any cast or wrap); (b) every node can
  answer "the locals I read" by walking its children, counting every value spelled into it, TS-only spans included.
- Missing for (a): `StepView` stood for `!`, casts and parentheses alike and keeps no wrapper text. This part adds the
  non-null step, `StepNonNull`.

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
     Every child that reads its input makes both answers "yes". The children that do not are fixed mion text with no
     other local and no user text: a `never` Map key in validate is the constant `false`; in validation errors it reports
     without reading. A dependency or context function call always passes the accessor (`A_x(k0)`).
   - 5b2 switched the typed wire walks and the union arms the same way. Old and new answers agreed in 825 of 825 reads of
     the Go suite and in all of about 10,000 of the comparison corpus.
   - So the exact answer equals the old one on every reachable input. Proof: pins written first on the old code
     (validate and validation errors of `Map<never, X>` and `Map<X, never>`, plus whole names on nodes), old and new answers compared in every read of the Go suite and the corpus, then the comparison tool.
   - They never disagreed, so C21 was not needed.

2. **Holes in "the locals a node reads" (the dangerous direction).** The tree answer is exact only if every place that
   spells a local is a value or a node built from one. Text that spells `el0` without carrying the value (a string
   helper such as a format check, `throwInvalidAt`, a hand-glued TS cast) would make the tree say "not read", drop the
   `const`, and ship a `ReferenceError`. No hole was left: the tree check already proves, in every family, that no text
   spells a local.

3. **TS-only reads.** A local read only inside a TS-only span (a cast) is "read" today, in both outputs, since the
   text check saw the marks. The tree answer counts references inside TS-only spans too. Phase C (part 7) may
   revisit; this part keeps it.

4. **Direct read keeps the old odd answer on bracket keys.** The regex refused a quoted key that holds `[` or `]`
   (`v['a]b']`), so `brandValue` writes `(v['a]b'] as T_id)` there and `v['a b'] as T_id` elsewhere. Both are valid
   TS; byte-identical output needs the same choice. Solution: the fact looks at the property name the step holds (user
   data, not generated text). A read from the end of a bracketed value, `v[0][(v[0].length - 1)]`, gets the same no.
   Pinned by a typed parse of `{'a]b': Brand}`. Dropping the parentheses is on the umbrella's kept-for-later list.

## Design

### What a value answers

No text is read (`codenode/accessor.go`):

- **`IsName`**: the value prints one bare name. After an unwrap or a replaced member, a value answers for its base
  (`IsDirectRead` too).
- **`IsDirectRead`**: a name followed only by member, position, index and from-end steps. No for a view (cast,
  parentheses), for an asserted value, and for brackets inside brackets (Blocker 4).
- **`InBrackets`** (from 5b1a): the last step is spelled `[…]`.
- **`NonNull(mark)`**: the value asserted once, as its own step (`StepNonNull`). A value already asserted, or an empty
  mark (untyped walk), comes back as it is. Emitters call `ctx.nonNull(v)`.

A decision on something that is not a value (a call, a constructor) says no: its node holds no accessor.

The four Map checks ask the check's nodes with `codenode.ReadsLocal`. `spellsIdentifier` has one caller left, the
type-ref scan (5c2).

### Stages

1. **Pins on the old code**: the Map checks, the brand cast, the post-constraint binding, the union wire, `depValExpr`,
   the typed union prepare. Unchanged after.
2. **Asserted**: `StepNonNull` and `ctx.nonNull` in every place that puts a TypeScript-only `!` on a value.
3. **Name and direct read**: `brandValue`, the post-constraint binding, `bindUnionWire`, the union prepare.
4. **Map checks** on `codenode.ReadsLocal`.
5. **Specs**.

Found on the way and fixed here: the union prepare built the same exclusion, cast and `!` again for every object member.
It builds them once per union now, with the same output.

## Tests

Go unit tests:

- `TestAccessor_AnswersFromItsSteps`, `TestNonNull_AssertsOnce` (`codenode`): the facts, over every step.
- `TestReadsLocal_WalksToTheLeaves` (`codenode`): whole names, `el1` is not `el10`.
- `TestMapChecks_BindOnlyWhatTheCheckReads`: validate and validation errors of Maps with a `never` side.
- `TestBrandValue_CastsAReadBareAndTheRestInParens`: one row per "no" answer, exact typed text.
- `TestBindUnionWire_BindsAllButAName`, `TestDepValExpr_AssertsAReadInBrackets`: a name is not bound, one `!`, never two.
- `TestAccessorWalks_SpellTheirReads`: from a type, the brand cast at a quoted and at a bracketed key, the format check,
  the union prepare's `!`, the Map entry's `!`.
- Each "no" answer was seen failing with the code changed to say yes.

No marker API change, so no `getRunTypeId` pair. Byte-identical proof: part 1's comparison tool.

## Docs

None: generated output and user-facing behavior do not change, in any byte.

## Fuzzing

None new: the comparison tool over the corpus and the compared answers are the oracle; the facts are total functions
over steps, pinned by a table.

## Out of scope

- Identity compares (`expr == elVar`, child equals accessor), statement ends, noop, guard apart from body: 5a1.
- Error paths and the throw builders: 5b2. Ctx fn parameters: 5b1a and 5b1b (values), 5b2 (their types from local
  kinds).
- `spellsIdentifier`'s last caller (type-ref scan) and the function itself: 5c2.
- Types on nodes, the TS-only spans as type fields, `TsText` / `tsMark` themselves: parts 6 to 8.

## Limits

- TS-only reads still count as reads (Blocker 3), so a typed and an untyped build bind the same locals, as before.
- The direct read fact keeps parentheses around a quoted key holding a bracket (Blocker 4), as before.

## Result

Output comparison against main at 1c95a23: SAME on all 32 runs. Old and new answers never disagreed.

## Done when

- No text check decides any of the sites above; `plainPath` and `isSimpleIdentifier` are gone.
- The stage 1 pins pass on the old and on the new code.
- Part 1's comparison tool shows no byte changed, every emit mode and target, after the final rebase.
- The simplify-comments pass ran on every touched source file, committed on its own.
