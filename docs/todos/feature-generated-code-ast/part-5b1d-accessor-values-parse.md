---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5b1d: accessor values in parse; throw builders take values

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), about 2,500 lines over the three parse files, about 260
places that spell an accessor, about 60 throw sites in parse plus 9 in the flat union files, and the throw builders
(the parse error API every later part prints paths through) change to take values. The `#before:` text marker
becomes a value. Output stays byte for byte the same.

## Status

Part 5b1d of the `feature-generated-code-ast` umbrella, phase B; fourth of the five 5b1 pieces (C25). The value
design, the transition pieces (raw value, text mirror, bridge node, twin check, spelling check) and the rules are
written once in `part-5b1a-accessor-values-validate.md`: read its "The value design" and "Blockers" first.

Waits for: 5b1a, 5b1b, 5b1c (and everything they wait for). Phase B order (C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a →
5b1b → 5b1c → 5b1d → 5b1e → 5b2 → 5a2 → 5c2 → 5e. Must not run beside any other 5b1 piece, 5c1a to 5c1c, 5b2, 5a2,
5c2.

## Problem

Parse throws at the failing value with its path. Today every throw builder takes the accessor as a string and writes
a placeholder (`\x00path:v.arr[i0]\x00`) that the parse path pass (until 5b2) resolves after the walk by reading the
finished text back with regexes. One case is worse than text: a read before an in-place unwrap is spelled by gluing a
marker into the accessor string (`v#before:dec0`), and the builder cuts the string at the marker to recover the
value for `utl.kindOf`. 5b2 wants every throw to hold a value it can walk to its root; that needs the builders to
take values first.

Tiny example, parse of a flat union arm decode today:

```text
const dec0 = v[0]; v = v[1]; … else {throw utl.invalid('union',\x00path:v#before:dec0\x00,utl.kindOf(v));}
```

After this part the throw is built from a read-before-unwrap value (base `v`, unwrap tagged by `dec0`); it prints the
same placeholder text, marker included, until 5b2 replaces the placeholder with a path.

## Context

### How parse builds accessors and throws today (main at `3e82a00`; 3e1, 3e2 change the form of bodies only)

- **Throw builders:** `pathPlaceholder`, `invalidAt`, `throwInvalidAt`, the dependency call path wrapper
  (`wrapDepCallPath`, called by the walker's dispatch for parse dependency calls; reads the context's accessor), all
  in `parse_path.go`; `throwBadKeyAt` (`parse.go`); `unionDecodeThrow`, `unionIndexThrow` (`union_flat.go`). The
  marker: `beforeUnwrap = "#before:"`, written by one site (the flat union tagged decode), cut by `invalidAt` (for
  the `kindOf` argument) and by the parse path pass (`pathExpr`, 5b2's).
- **Throw call sites:** parse about 45, parse unions about 13, parse union group 2, flat union files 9 (converted to
  values in 5b1b, throws through the bridge), typed wire files about 52 (5b1e).
- **Parse accessors:** properties (member builder), index signatures and pattern properties (`for (const k0 in v)`,
  `v[k0]`), tuple slots via the tuple model's index, Map and Set entries, the propertyNames key check, the format
  check (`emitFormatValidateCheck`, passes a raw value to the format since 5b1b), the validate-backed match
  (`parseValidateMatchExpr`), dependency calls (`emitDepCall` string form, `?.fn(…) ?? true` validate probes).
- **Parse unions** (`parse_union.go`): member probe locals (`u0`, probe results), keyed object parse into a local
  (accessor swap, converted to the setter in 5b1a with a raw value), the union key assertion (validate union keys,
  converted in 5b1a).
- **Parse union group** (`parse_union_group.go`): its own locals, three accessor swaps (setter since 5b1a, raw
  values), `containsLoop` (validate's, string form wrapper since 5b1a), and the one explicit-parameter hoist: a
  context function with parameter `x0: any` called with its target.
- **Last string-form callers here** (C16): after 5b1c, the parse files are the last callers of the child setter's
  string form, the dependency call builder's string form and `containsLoop`'s string form; typed wire still calls
  the string forms of the throw builders, the index signature read, the tuple helpers and the inherited-name read.

### Decisions that bind this part

Those listed in 5b1a. Plus: C15 gives error paths to 5b2 (this part changes no path text: the placeholder stays);
C25 puts the throw builders and the marker here; C26's tests stay green.

## Blockers

1. **The placeholder must print exactly today's text** (the parse path pass reads it until 5b2). Solution: a throw
   builder given a value writes the same pieces as today with the value as a listed leaf inside the placeholder and
   in `kindOf(…)`. For a read-before-unwrap value the placeholder writes base, the marker text, then the unwrap's tag
   local, and `kindOf` gets the base: the same bytes, no string cut. The marker constant stays only for the parse
   path pass (5b2 deletes it with the pass).
2. **The flat union files are 5b1b's.** Their nine throw sites are converted here (after 5b1b, so allowed): the
   bridge goes; the tagged decode site passes the read-before-unwrap value built from 5b1b's unwrap.
3. **Typed wire throws** (5b1e) keep the string forms: one-line wrappers that wrap their input in a raw value (C2),
   deleted by 5b1e.
4. **The explicit-parameter hoist.** Its parameter is a new local value (element kind, bound to the target value, its
   TS-only `: any` annotation kept as today) and its argument is the target value; the hoist API from 5b1a takes both
   as values. Same text: `const ctxFn0 = function(x0: any){…}` / `ctxFn0(<target>)`.
5. **The dependency call path wrapper reads the context.** Solution: it takes the current value from the context's
   value field (5b1a), not the text mirror; the walker's dispatch call does not change.
6. **The `?.fn(…) ?? true` probes and the validate-backed match** spell the accessor inside a text call. Solution:
   built as nodes listing the value (the spelling check rows for parse prove no text spelling is left).

None other found. Checked: no marker API change; no kind switch changes; disk caches hold rendered text only; the
parse path pass sees the same text.

## Design

### End state of this part

- Every throw builder takes values: the expected label and the failing value (or a read-before-unwrap value); the
  path wrapper takes the context's value. They print today's placeholder and `kindOf` text, values as leaves.
- The read-before-unwrap value exists (5b1a's table): built from an unwrap value and its tag local; prints the base;
  in a placeholder prints base, marker, tag. `invalidAt` no longer cuts a string.
- parse, parse unions and the parse union group build every accessor with the helpers and list each value where they
  spell it: properties, index signature and pattern keys, tuple slots, Map and Set entries, probe and union locals,
  format and match checks, dependency calls, the explicit hoist.
- Deleted here (last callers gone, C16): the child setter's string form, the dependency call builder's string form,
  `containsLoop`'s string wrapper, the format call's raw value from parse. String forms still left for typed wire
  (5b1e): throw builders, index signature read, tuple helpers, inherited-name read.
- Spelling check rows cover the three parse families; the flat union rows now include their throws.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: re-count throw sites per file, re-check the wrappers left by 5b1a to 5b1c, the
   marker's writers and readers. Fold differences into this todo.
2. **Throw builders take values;** string forms become wrappers for typed wire; the flat union sites convert; the
   read-before-unwrap value replaces the marker glue at its one writer.
3. **parse** converts.
4. **parse unions** convert.
5. **parse union group** converts, the explicit hoist included.
6. **Delete** the string forms whose last caller went.
7. **Proof:** twin check and spelling check clean over the full Go suite; comparison tool after the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1, 5c1a to 5c1c, 5b1a to 5b1c)

| Where | Context accessor reads (swaps) | Member builds | Local allocations (some accessor locals) | Throw sites | Hoists | Spellings (about) |
| --- | --- | --- | --- | --- | --- | --- |
| parse | 12 | 3 | 21 | 45 | 0 | 200 |
| parse unions | 6 (2) | 3 | 12 | 13 | 0 | 30 |
| parse union group | 9 (3) | 1 | 19 | 2 | 1 explicit | 30 |
| flat union files (5b1b's) | | | | 9 (1 with the marker) | | |
| throw builders | | | | 7 definitions | | |

## Tests

- Go unit tests (parse array, atomic, object, recursive, strategies, unions; parse path tests) pass with expectations
  unchanged: the placeholder and resolved paths are the same text.
- New pins: a flat union tagged decode that fails after the unwrap (`'$.u'` path, `kindOf` on the unwrapped value),
  a nested member unwrap (`sub0`), a propertyNames key failure (`throwBadKeyAt`), a dependency call path wrapper
  under a loop (`$.arr[` + `i0` + `]`), the explicit hoist's `x0: any` in typed output.
- Spelling check rows for the parse families; twin check clean; the C26 fix's tests pass.
- Every Go test passes; JS suites on a bootstrapped host (`pnpm test`), parse suites included; comparison tool `SAME`
  after the final rebase, every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output, error messages and paths stay the same, and no page describes the placeholder.

## Fuzzing

None new: output is byte-identical; the comparison tool and the existing parse path tests are the oracle.

## Out of scope

- Paths printed from values, the placeholder and `#before:` constant gone, the parse path pass, its regexes, binding
  collection, `passPathReads`, `addParam`, `addCallArg`: 5b2.
- Typed wire walks and their throw calls; the remaining string forms and every transition piece: 5b1e.
- Facts read off values (plain path, `!`, local read): 5a2.

## Limits

- Paths are still resolved from printed text by the parse path pass until 5b2.
- Typed wire throws still pass raw values until 5b1e.

## Done when

- Every throw builder and the path wrapper take values; no emit site glues `#before:` into a string; `invalidAt`
  cuts no string.
- parse, parse unions and the parse union group spell accessors only through values (spelling check rows pass).
- The string forms listed as deleted here are gone with no wrapper left.
- The twin check found no disagreement; the C26 fix's tests pass.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
