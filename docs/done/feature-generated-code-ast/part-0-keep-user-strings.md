---
type: fix
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-19
---

# Keep user strings as written: the squeeze in `Finalize` goes

## Size

medium: one area (the Go emitters in `typefunctions`), several files, one small shared helper, no new abstraction.
Tests add one Go table test and cases to existing run-types suites.

Final: as sized.

## Status

Part 0 of the `feature-generated-code-ast` umbrella (`feature.md`, in `docs/todos/` until its last part ships). Nothing comes before it. Part 1
(the output comparison tool) takes the output after this part as its reference, so this part must leave mion's own
generated code byte for byte as it is today: only bodies holding a user string with doubled spaces or `;;` change.
No open question: the owner allowed the statement-join helper on 2026-12-19 (Blockers, "Who decides where a `;`
goes").

## Todo check (2026-12-19)

No change. Range a0d09fb..origin/main (2b61bea): one commit, docs only. The measurements above (b812f88) still
hold: `git diff b812f88 origin/main` touches only `docs/todos/`. The 11 squeezing `Finalize`s, the test copy and
`addFullStop` are where this spec says. No earlier part has merged.

## Problem

Every walker family runs its finished function body through one cleanup before shipping it. The cleanup squeezes
runs of spaces or tabs into one space and runs of `;` into one. It does not know what a string is, so it also
changes the user's own strings and property names that sit in the body.

Measured with a throwaway Go test that compiles every registered family over a literal type `'a  b;;c'` and an
object with a property `'first  name;;x'` holding a `Date` (re-check: loop the family registry, compile each root
with a plain walker, print the body):

- validate: `return v === 'a b;c'`. So `createValidateFn<'a  b'>()` refuses `'a  b'` and accepts `'a b'`.
- validationErrors: `if (!(v === 'a b;c')) nRT(...)`, same wrong verdict, and the error path says `first name;x`.
- parse (all eight variants): `if (v !== 'a b;c') throw ...`, reads `v['first name;x']`, writes `r0['first name;x']`,
  error path `'$.first name;x'`.
- JSON encoders: `{'first name;x': v['first name;x'].toISOString(), ...}`. The real key is `first  name;;x`, so the
  read is `undefined` and `.toISOString()` throws.
- JSON decoders (mutate, clone, compact): read and write `first name;x`, so the value under the real key is never
  restored, and the clone decoders build an object with the wrong key.
- removeUnknownKeys (all three): returns `{'first name;x': new Date(v['first name;x'].getTime())}`, which throws.
- Strict validators: the hoisted key list keeps the right name (`['first  name;;x','k']`), but the body reads the
  squeezed one, so a valid value is refused.
- JSON Schema and class serializer registration are right today: their `Finalize` does not squeeze.

Wanted: every user string and property name comes out exactly as written, in every family and emit mode.

## Context

### How it works today

- A walker family (validate, validationErrors, parse, the JSON families, removeUnknownKeys, formatTransform, and
  their strict / union-keys / strategy variants) builds one function body as text. At the end the walker calls the
  family's `Finalize`, which normalises the text and decides whether the body is a noop (empty, `true`,
  `return true`, `return v`).
- Eleven emitter types call the squeeze (`normaliseWhitespace`, in the walker file) first thing in `Finalize`:
  validate, validationErrors, parse, prepareForJson (mutate and clone), restoreFromJson (mutate and clone), compact
  encode and decode, removeUnknownKeys, formatTransform. JSON Schema and class serializer registration return the
  body untouched. One test emitter (the lying-noop emitter in the noop tests) copies the squeeze too.
- The squeeze only sees the inline body. Hoisted context items (regex constants, key lists, pure fn fetches, hoisted
  ctx fns) are not squeezed. That is why a strict validator's key list is right while its body is wrong, and why
  template literal and pattern regex sources were never affected (they are hoisted).
- Parse writes its error paths as placeholders and fills them after `Finalize`, from the squeezed body. With the
  squeeze off, nested paths come out as written: `'$.a  b;;c['+i0+'].first  name;;x'` (checked).
- Every user string reaches the body through the shared JS quoting helper (`jsquote`, via the family's `quoteJS` /
  `quoteJSDouble`), which escapes a tab as `\t`. A property name in dot form is a plain identifier. So a raw tab from
  a user never reaches the body: the tab half of the squeeze never touched a user string. Only doubled spaces and
  `;;` inside quoted strings were broken. Re-check: the quoting table test pins `"tab\there"` → `'tab\\there'`.
- No JS package squeezes generated code. The only other squeeze over code is the pure fn id hash, out of scope.

### Measured on main at b812f88 (2026-12-19)

How: temporary logging (reverted) of every squeeze input and output, then of every factory text the module
renderer receives (the JS `code` string and the typed factory), over the full Go suite
(`go -C ts-go-runtypes test ./pkg/... ./cmd/...`, run-types dist built). Then the same run with the squeeze turned
into a no-op, and the rendered sets compared.

- The squeeze ran 43,179 times over 5,636 distinct bodies. It changed 406 of them, every one only by turning `;;`
  into `;`: 401 validationErrors bodies, 4 prepareForJson mutate, 1 formatTransform. No input held a doubled space or
  a tab. (The umbrella's "about 370 bodies" came from a smaller run; same conclusion.)
- Rendered output: 19,527 distinct factory texts (9,723 JS code strings, 9,804 typed factories). None holds `;;` or a
  doubled space today. So hoisted items and the JS text left after stripping type marks never write `;;` today.
- Squeeze off: 497 distinct texts change (247 JS, 250 typed). Each change is only `;;` where today has `;` (487 extra
  bytes over the JS ones, at most 23 in one factory). Nothing else moves, noop verdicts included.
- Squeeze off: one Go test fails, the typed-wire test that expects a mutate encoder to write `delete v.u;delete v.w;`
  (it gets `delete v.u;;delete v.w`). The others never assert exact `;` runs.
- No Go string literal in the emitters holds `;;` or `for (;;)`.

### Where `;;` comes from

Two layers both end statements:

- The walker, when it places a statement child inside a statement parent, adds a `;` unless the child already ends
  with `;` or `}` (`addFullStop`).
- The parent then joins its children with `;` (a join with `";"`, or `a + ";" + b`).

A child that ends with `;` gets a second one. A child that ends with `}` gets exactly one from the joiner (`};`),
and that `;` is in today's output. Measured origins (attributed to the node whose emitter produced the new `;;`):

- validationErrors: object and class member lists, tuple members (a rest loop after fixed members too), arrays,
  properties, tuple members, and the strict mode's unknown-key report appended after the members
  (`...nRT(...);;if (!(er.length === ne0) ...`, `...;;const unk0 = ...`).
- prepareForJson mutate: the object member join (`delete v.u;;delete v.w`), also inside a class serializer's
  `else` branch.
- formatTransform: the object member join.

Other places can produce it for inputs the corpus lacks: validationErrors' constraint appends (format, contains,
patternProperties, propertyNames) put `;` after the base code, which may end with `;`. About 22 joins with `";"`
and about 40 `+ ";" +` concatenations exist across the families; most join fixed text the same line wrote.

### Decided with the owner (umbrella)

- The squeeze goes whole, in every family. The space half goes with no change to mion's own code. The `;` half goes
  once the emitters stop writing `;;`.
- It must go before the migration: it rewrites finished text, so the later join could not be a plain `root.Src()`,
  and "byte for byte the same" would keep the bug.
- The owner's rule (2026-12-19): never use a regex or a text search to read or change source code, generated or
  handwritten; use the AST. Only exception: a quick check that decides whether to look at a file and never changes
  it.
- The umbrella keeps today's checks on a child's text (`HasSuffix(code, ";")`, `addFullStop` and friends) until
  phase B, where part 5a replaces them with a node field "ends with a statement".

## Blockers

**Who decides where a `;` goes (settled: the owner allowed the helper, 2026-12-19).** Without the squeeze,
today's bytes need one fact at each join: does the left statement already end with `;`? Today's output has `;`
between statements exactly when it does not. Only the text knows that today; the emitters keep no such fact.

- Chosen: one shared statement-join helper beside `addFullStop`: it writes `;` between two statements unless the
  left one already ends with `;`. Every statement join in the squeezed families goes through it. Output equals
  today's by construction: where the left does not end with `;` it writes what the join wrote; where it does, it
  writes what the squeeze left. It reads only the last byte of a complete statement mion built, which a user string
  cannot fake (a statement never ends inside a quote). It is the same fact `addFullStop` already reads, kept in one
  place, and part 5a removes both with the "ends with a statement" node field. It is a read of generated text, which
  the rule forbids for new code: the owner allowed this one on 2026-12-19, until part 5a.
- Alternative: delete the squeeze only and accept `;;` (an empty statement, valid JS). No text read, the smallest
  change. Rejected (owner, 2026-12-19): mion's own output changes (about 250 factories in the Go corpus, about
  490 bytes, some shipped to clients), part 1's reference then carries the `;;`, and removing them later is an
  output change inside phase B, whose parts promise identical bytes.
- Rejected: joiners concatenate and rely on the walker's `addFullStop`. A child ending with `}` then loses its `;`
  (`}if` instead of `};if`, a byte change), and an expression statement ending in an object literal followed by a
  statement starting with `(` would turn into a call.
- Rejected: the walker stops adding `;` and the joiners keep theirs. The last statement in a block loses its `;`
  (`{a;b}` instead of `{a;b;}`), a byte change.
- Rejected: a field on the code value saying "ends terminated". It is still set from the same text read, touches
  far more code, and is part 5a's job on nodes.
- Rejected: a string-aware squeeze. A scanner over generated text, exactly what the rule forbids, and the join would
  still not be a plain print.

**Proof beyond the Go corpus.** The Go suite is a sample. The run-types suites generate far more types, and a
statement join the Go suite never reaches could still double. Solution: route every statement join in the squeezed
families through the helper (not only the measured ones): output stays identical by construction wherever the left
does not end with `;`, so converting extra sites is safe. Then prove it, without committing any of the proof:

- Go: log every rendered factory text over the full Go suite on main and on the branch; the two sets must be equal
  except the new tests' own types.
- JS: with a temporary detector that logs any body the old squeeze would have changed, rebuild the binary and run the
  run-types suites (default, ts-emit and fixed-tuples configs) on a cold cache (a warm cache hit skips `Finalize`).
  Only bodies from the new test cases may show up.

**A test that pins `;` runs.** The typed-wire test expecting `delete v.u;delete v.w;` passes unchanged with the
helper. No other Go test asserts exact `;` runs (measured).

**Noop detection.** Each `Finalize` compares the body with `""`, `true`, `return true` or `return v`. The squeeze
never changed those (no doubled space in any input, and it does not trim), so the checks keep working on the raw
body. validationErrors keeps its trim.

**Disk cache.** It stores rendered text. Its fingerprint carries the binary identity (version, plus mtime and size),
so a new binary never serves a squeezed body. No `FormatVersion` bump.

**Order with other work.** `typefunctions` changes almost daily: keep the PR short and rebase often. Part 1 waits
for this part.

## Design

End state:

- No family normalises its body. `Finalize` only decides noop on the text as built. The squeeze function is gone,
  with its copy in the lying-noop test emitter.
- Emitters stop writing `;;`: every statement join in the families that squeezed today (validate, validationErrors,
  parse, the six JSON families, removeUnknownKeys, formatTransform) uses one statement-join helper next to
  `addFullStop` (the owner's choice above). A join of a list and a join of two pieces both go through it. A fixed
  piece that starts with `;` today (for example `";if (" + guard`) passes without its `;`, and the helper adds it.
  Built as two helpers in `walker.go`: `endStatement` (adds `;` unless the text ends with one) and
  `joinStatements` (a join that uses it and skips empty parts, so it also replaced the unknown-key code's
  empty-dropping join). The formats sub-packages needed none: each of their statements is written whole on one line
  and ends with `)` or `}`. Joins whose left piece is fixed text ending in `}` or `)` (class serializer lookup and
  rebuild, the unknown-key report) keep their written `;`: they cannot double it.
- One place reads "ends with `;` or `}`": `terminated` (a copy of `addFullStop`) and five inline copies in
  `validationerrors.go` and `union_flat.go` became `addFullStop` calls, so part 5a has three helpers to replace.
- Comments that say `Finalize` "normalises" the body (the emitter interface, the walker's body field) say it decides
  the noop only.
- Mion's own output is byte for byte today's. What changes: only the inline body text holding a user string with two
  or more spaces in a row or `;;`, which now comes out as written. That covers literal type values, property names
  (reads, writes, object keys, `in` tests, error paths in validationErrors and parse), union discriminator cases,
  enum member values and format params written inline in a body. Hoisted items never changed and do not change now.
  Tabs change nothing (always escaped).

Stages, each leaving the tree green:

1. Add the helper and route every statement join of the squeezed families through it. With the squeeze still on,
   output cannot change; the Go suite stays green.
2. Remove the squeeze from every `Finalize` and delete it. Run the A/B proof (Blockers). Only the new test types'
   bodies may differ.
3. Tests (below).

## Tests

- Go, in `typefunctions`: one table test over the family registry, so a new family without a row fails. Two roots:
  a literal type `'a  b;;c'`, and an object whose properties carry doubled spaces and `;;` in their names and hold
  values every family acts on (a `Date`, a `bigint` for the mutate encoder, a format-branded string for
  formatTransform). Compile each family plain and typed, and with the default and the scriptc profile. Read the
  result with the TypeScript parser (as `tsannotate` does), never with a text search: collect the values of every
  string literal and assert that the strings the family outputs (its row lists them) appear exactly as written and
  no squeezed form of any appears. The family that shows no user string (class serializer registration) has an
  empty row that says why. A table test pins the join helpers: one `;` between statements, empty parts skipped.
- JS, in the existing run-types suites, as new cases in the group they fit (validation, serialization, cloning,
  parse, format-transform). The strict case went to `features/unknownKeys.test.ts`, which the scriptc lane
  compiles: `strict-validation/Strict.ts` mirrors the benchmark's strict cases one for one. format-transform also
  got a `replaceAll` whose search and replace values hold `  ` and `;;`: format params are written inline, so the
  squeeze changed them too:
  - a literal `'a  b;;c'`: the value is accepted, each squeezed form (`'a b;;c'`, `'a  b;c'`) refused, with the
    right error path;
  - an object with `'first  name'` and `'a;;b'` properties: round-trips through every JSON strategy, keeps the key
    in removeUnknownKeys, parses with the right key and error path, transforms the value under that key.
  The suites run in the default, ts-emit and fixed-tuples configs and the scriptc lane, which covers every emit
  mode. If a new case cannot build or run under scriptc, mark it with the suite's skip entry and its reason.
- No marker API test changes: the cases call the create functions, not `getRunTypeId`.

## Docs

Docs: none, because the output now matches the written type and no page describes the squeeze.

Docs that could go stale once this merges: the umbrella's "Findings: the cleanup that changes user strings
(part 0)", and its phase B list of checks on a child's text, which should name the new join helper for part 5a. The
code-style example "squeezing spaces with `[ \t]+` ... turned `'a  b'` into `'a b'`" stays: it describes the wrong
approach, still true as a lesson.

## Fuzzing

None: the bug is deterministic and the suite cases pin it in every family and mode.

## Out of scope

- The pure fn id hash squeezes spaces inside strings too (`s + 'a b'` and `s + 'a  b'` get one id). The owner's
  call: it stays for now (umbrella, Out of scope).
- Removing the existing checks on a child's text (`addFullStop` and friends) and the new join helper: part 5a.
- The parse error path display form (`$.first  name;;x` uses dot form for a non-identifier name): unchanged.

## Limits

- Scanners that phase B removes (parse error paths, live context items, type imports) still read the body as text.
  A user string can mislead them exactly as before; this part neither fixes nor worsens that (parts 5b and 5c).
- The join helper reads the last byte of a statement mion built. It stays until 5a.

## Done when

- No `Finalize` normalises the body; the squeeze and its test copy are gone.
- A user string or property name with doubled spaces or `;;` is generated exactly as written, in every walker family,
  plain and typed, default and scriptc profile (the Go table test), and behaves right at runtime in every suite and
  emit mode (the suite cases).
- Mion's own generated output is byte for byte today's: the A/B Go comparison and the cold-cache detector run over
  the run-types suites found no body change outside the new test types. The PR description states both results.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, `pnpm test`, `pnpm run lint` and the scriptc lane pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Result

- Go A/B over the full Go suite (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`): 9,876 distinct rendered factory
  texts on main and on the branch, the same set. On main the squeeze changed 406 bodies, all `;;`, none a doubled
  space; on the branch no body holds anything it would change.
- JS detector, cold cache (`MION_CACHE_DIR=""`), run-types suites in the default, ts-emit and fixed-tuples configs:
  32,914 distinct rendered texts; 32 bodies the old squeeze would change (28 with a doubled space, 29 with `;;`), all
  from the new test types; none from mion's own code.
- JS A/B, full `pnpm test`, cold cache, main vs branch: every one of main's 38,711 distinct rendered texts comes out
  of the branch byte for byte (random mock samples aside). The branch's 56 extra texts all come from the new test
  types.
