---
type: chore
spec: full-plan
size: complex
status: done
created: 2026-12-20
final-size: complex
---

# Generated code as nodes, part 5d: format error keys and pure fn types on the AST

## Size

`complex`: two Go areas in one PR, each `medium` alone. Area A, the `formats` package and its error-keys generator
command: one new method on the format interface, implemented by 18 emitter types, a test-only hook, the scan deleted.
Area B, the pure fn typed copier and the `tsannotate` helper it already uses: one small walk over a type's syntax tree
with its coverage test, one shared helper, and the published pure fn signature's alias rename moved off a text replace
(C24, a few lines in `purefnindex/artifact.go`). No new abstraction, no flag, no diagnostic. Two unrelated areas in
one PR (owner's "merge small, split big", 2026-12-20) → the larger size; still nothing bigger than `complex`.

Final size: `complex`, as planned: 18 emitters, the generator and three pure fn helpers, each area `medium` alone.

## Status

Part 5d of the `feature-generated-code-ast` umbrella (phase B: nothing reads generated text back to make a decision).
It is the merge of the former 5d (formats declare their error keys) and 5g (types copied from a developer's pure
function judged on the AST), one part and one PR (coordinator decision C18, 2026-12-20). The umbrella's 5d line names
5g as folded in; 5g has no line of its own. Coordinator C24 adds one small item to area B: the alias rename in
`purefnindex/artifact.go`'s `artifactSignature` (`strings.ReplaceAll`), below.

- **Independent of every other part.** Planned against the state after part 4, but it depends on no phase A or phase B
  part. Area A: leaf format checks stay single text pieces through phase A, and the old scan reads the errors check
  through the format's string method, which every phase A part keeps (3h's Blockers: the format string methods are
  interface methods, kept by part 4); 5a1 to 5c2 do not touch the error-key path. Area B: touches only
  `purefunctions/typedtext.go` and its test, `tsannotate/tsannotate.go` and its test, and `purefnindex/artifact.go`
  and its test (C24); no part 3 draft (3a, 3b, 3c1, 3c2, 3d, 3e1 to 3e3, 3f, 3g, 3h), part 4 or part 10 names either
  file or package (re-check: search for `tsannotate`, `purefunctions`, `purefnindex` and `typedtext` over the part
  todos; part 10 says the same from its side).
- **Starts after 3h is merged.** Area A's format files are the files where 3h gives the structural formats their
  node forms (a text conflict only, no shared logic). Never beside 3h.
- **May run beside** the other part 3 builds (3a, 3g, 3b, 3f, 3c1, 3e1 to 3e3, 3c2, 3d), part 4 and part 10: no
  shared files.
- **Later neighbour:** part 8 deletes `tsannotate.EmittedFunction` in the same `tsannotate.go`: a plain rebase,
  whichever lands first.
- Its only output change: the broken `/*(*/ async x => x` arrow in a typed pure fn becomes valid. Its only published
  artifact change (C24): a string literal type spelling an alias and a dot keeps its text. Coordinator C34 then
  accepted three more typed output changes, listed in "What shipped". Every other input writes the same bytes.

## Todo check (2026-12-20, 77389cb..85c01c0)

No change. Only 3h's commits touch these areas (6a8ee45, f8df483, 3ea67ba). The push writer is still the one place
that writes `formatPath`; 3h's structural node forms embed its text, so the hook at the writer sees both forms. Every
fact below still holds on main.

## Problem

The repo rule for code mion generates: never read it back; keep the fact when writing it. The same rule reads code
mion did not write with the TypeScript parser, never with a text search. This part fixes three places that break
it, in two areas.

### A. Format error keys are read back out of emitted JavaScript

An error key is the last segment of `formatPath` in a format's validation error, the name of the param that
failed (`max`, `pattern`, `uniqueItems`, `@` for an email with no `@`). The TypeScript side exposes the full set
per format as a type and as data, so a developer can switch over every key a format can report.

Today the keys are found by reading text: the error-keys generator runs each format's validation-errors check on
a throwaway context, once per sample params set, then runs a regex over the emitted JavaScript for
`formatPath:['<key>']` and collects the matches. Example: the `numberFormat` sample with `max: 10` emits
`er.push({expected:'number',path:pth.slice(),format:{name:'numberFormat',formatPath:['max'],val:10}})`, and the
regex reads `max` back out of it.

Who notices: nobody yet. The scan is correct today because one writer produces every push and a test pins the
pairing. It is still the one `regexp` import in the `formats` package's non-test code, and the umbrella's
`Done when` adds a contract test that fails on any such import.

### B. Types copied from a developer's pure function are judged on text

When mion writes typed modules (emitMode `ts`), a developer's pure function ships with its own types kept: the
"typed copier" takes the function's source, copies in the module-level aliases and interfaces it names, and types
`any` what cannot travel. Two of its decisions read text instead of the syntax tree.

1. **Does a `typeof x` type name anything?** For `typeof x` where `x` lives outside the function, the copier asks
   the checker to print x's type, then runs a word regex over the printed text (`namesNothing`): every word must be
   a type keyword (`string`, `readonly`, `null`, …) after quoted strings are blanked, and the text must not hold
   `...`. Yes → the printed type is written in place of `typeof x`; no → `any`.

   ```ts
   const SIZES = ['s', 'm'] as const;   // module level
   (size: (typeof SIZES)[number]) => …  // ships as (size: (readonly ["s", "m"])[number]) => …
   (cfg: typeof config) => …            // config = {big: new Box()} ships as (cfg: any) => …
   ```

2. **Does an arrow's one parameter have parentheses?** An untyped parameter gets `: any`; a bare `x => …` must
   be parenthesised first. The copier looks for a `(` in the source text between the arrow's start and the
   parameter (`isBareArrowParameter`). A comment fools it. Proven on main (a temporary probe, deleted):

   ```ts
   const f = /*(*/ async x => x;   // ships as:  const f =  async x: any => x;   (syntax error)
   const g = async x => x;         // ships as:  const g = async (x: any) => x;  (right)
   ```

   The arrow's start includes the comment before `async`, so the `(` in the comment counts. The broken text reaches
   the typed module (no parse check runs on it outside tests: `TypedStripsToCode` is test-only) and the developer's
   build fails to type-check.

3. **Renaming a type alias in a published signature** (C24). A typed pure fn's signature is stored as text that
   reads each named type through an import alias (`(a: T$a.Opts) => string`). When a package is published,
   `artifactSignature` (`ts-go-runtypes/pkg/cachegen/purefnindex/artifact.go`) swaps each private alias for the
   public one with `strings.ReplaceAll(sig, alias+".", publicAlias+".")`: a text search over a type the developer
   wrote. It cannot tell an alias from the same characters inside a string literal type (`'T$a.x'`). Aliases are
   fixed-length hashes, so one alias never prefixes another; the literal case is the only wrong answer, and no
   fixture holds it.

`tsannotate` (which types the JS body of an untyped pure fn, and mion's own factories) has its own text version of
question 2: it skips trivia, then checks whether the text at the arrow's start begins with `async`. Its answers
are right today, but it is the same question answered from text, on code mion did not write.

## Context

### A. How error keys work today

- **The writer.** Every format error push is built by one helper in the `formats` package (`FormatErrCall` and its
  `With` variant, which adds extra format properties such as `errorType`). It takes the key as a plain Go string
  and writes `formatPath:['<key>']`. Re-check: search the `formats` package for `formatPath`; outside that helper
  only comments name it. About 30 non-test call sites in the format subpackages (string, structural, datetime,
  numeric), some through small local wrappers (the string formats' `formatErrAs` / `formatErrWithType`, the
  datetime bound loop). Keys are always Go constants or come from a fixed Go list (the datetime and temporal bound
  keys `min` / `max` / `gt` / `lt`, the number format's param loop). No key is ever built from user input.
- **The scan.** `ScanErrorKeys` (regex over the emitted text) is wrapped by `ErrorKeysForParams` (looks the format
  up, runs its validation-errors check on a scratch context, recovers from a panic with no keys). `AllErrorKeys`
  unions that over the format's sample params sets. These all live in the `formats` package's error-keys file.
- **The samples.** A separate data file in the `formats` package lists, per format name, the params sets that
  reach every validation-errors branch, plus params excluded on purpose with a reason. They do two jobs: drive the
  scan, and feed the generated `FormatSampledParams` type (a TypeScript type test fails when a format's param type
  names a param the samples neither set nor exclude).
- **The consumer.** The generator command (`cmd/gen-format-error-keys`, run by `pnpm miondevx core codegen
  errorkeys`, CI runs it with `--check`) writes the committed
  `packages/run-types/src/go-generated/formatErrorKeys.generated.ts`: `FormatErrorKeys` (a union per format),
  `FORMAT_ERROR_KEYS` (same keys as data) and `FormatSampledParams`. Its own Go test checks each committed
  `FORMAT_ERROR_KEYS` row against `AllErrorKeys`.
- **Nothing else.** The scan never runs during a compile: it is generator time and test time only. Re-check:
  callers of `AllErrorKeys` are the generator and its test; `ErrorKeysForParams` is called only from its own unit
  test and `ErrorKeysFor`.
- **Dead code beside it.** `ErrorKeysFor` (by run type) and `EveryErrorKey` (union over all formats) have no
  caller anywhere in the repo. Re-check: search for both names.
- **Kept beside it.** The scratch emit context (`ScratchEmitContext`) lives in the same file. The resolver's mock
  site checks embed it to collect format diagnostics with no compile. It has nothing to do with keys and stays.

### A. Facts gathered (re-check each)

- 24 format names, 18 emitter types: the temporal emitter is one type registered for six names, the collection
  emitter one type for Set and Map; the array and object formats register twice under one name (two kinds).
  Re-check: count `Register(` calls and `EmitValidationErrorsCheck` method definitions under `formats/`.
- Today's keys per format are exactly the `FormatErrorKeys` rows of the committed generated file (e.g.
  `numberFormat`: `gt | integer | lt | max | min | multipleOf`; `ip`: `version`; the six temporal formats: `gt | lt
  | max | min`; `creditCard`: `creditCard | networks`).
- Keys are attributed to the format whose check emitted them, not to the `name` written in the push. The email
  format reuses the domain checks for its domain half, whose pushes carry `name:'domain'`, so `email` lists
  `hyphen`, `maxParts`, `minParts` too. Keep that answer here: the generated file must not change.
- Some samples emit no key at all for a format (`numberFormat` with only `float` and `isCurrency`): a sample set
  can be empty, the union cannot.
- `formats` tests and the generator test pass on main today (`go test ./pkg/cachegen/typefunctions/formats/
  ./cmd/gen-format-error-keys/` from `ts-go-runtypes`).

### B. How the typed copier works today

- Runs only when the session writes typed modules (the file cache is typed); it renders the function's span with
  a list of text edits (comments dropped, dependency ids lowered, type names renamed or replaced).
- One walk over the function's syntax tree, one switch on the node kind (`transformTypeName`), with a coverage test
  that gives every type syntax kind a row (`TestTypedCode_EveryTypeNameKindHasARow`, the pattern to copy).
- `typeof x`: kept as written when x is declared inside the function or is global; otherwise replaced whole, by
  the printed type (wrapped in parentheses unless its parent already is one) or by `any`.
- Untyped parameter, not typed by its context and not a setter's: gets `: any` after its name (or `?`), and a
  bare arrow parameter gets `(` before and `: any)` after.
- The typed text is not part of the pure fn id (`TestTypedCode_TypesDoNotReachTheID`) and is not in the disk cache
  (`diskcache` stores no typed pure fn code): no id moves, no `FormatVersion` bump. It does ship in the
  `mion-pure-fns/` artifact of a published package (`purefnindex`), whose text this part keeps byte for byte (apart
  from C24's literal case).

### B. Facts gathered (main, 2026-12-20)

**The printer's own syntax tree is reachable.** `TypeToStringEx` builds a type node with the checker's node builder
(`TypeToTypeNode`) and prints it. The same builder is public on the checker. A temporary probe built the node for
35 `typeof` types and printed each kind it holds; the walk over that tree gives the regex's answer on every row.
Its findings (re-check by building the node with the flags below and listing `ForEachChild` kinds):

| Printed type | Today | Why, in the tree |
| --- | --- | --- |
| `readonly ["a", "b"]`, `readonly []`, `readonly [readonly [1]]` | names nothing | type operator `readonly`, tuple, string / number literals |
| `5`, `0.5`, `-3` | names nothing | numeric literal (with a prefix minus) |
| `1e+21`, `1e-7` | names something | numeric literal whose text holds an exponent letter |
| `10n` | names something | bigint literal: its `n` reads as a word |
| `{ readonly a: 1; }`, `{ f(): number; }` | names something | identifier property or method name |
| `{ readonly 'a-b': 1; }`, `{ readonly 1: "x"; }`, `{ readonly 'x y'?: 1 \| undefined; }` | names nothing | quoted or numeric property name |
| `{ readonly string: 1; }` | names nothing | identifier name that spells a type keyword |
| `() => void` | names nothing | function type, no parameter |
| `(x: number) => number` | names something | parameter name `x` |
| `(string: number) => number` | names nothing | parameter name spells a keyword |
| `{ [k: string]: number; }` | names something | index signature parameter name |
| `[first: string]` | names something | named tuple member |
| `[number, ...string[]]` | names something | rest element: the `...` check |
| `` `a${string}` ``, `` `string${number}` `` | names something | every template literal type: `$` of `${` reads as a word |
| `E.A`, `Al`, `Date` | names something | type reference (qualified or not, global or not) |
| `symbol`, `string`, `boolean`, `undefined`, `object`, `{}` | names nothing | keyword types, empty type literal |
| `any` | names something | `any` is not in the keyword list |
| `"it's \"q\""` | names nothing | string literal |

So today's answer, stated on the tree: the type names nothing when every node in it is one of: a keyword type from
the list (`string`, `number`, `boolean`, `bigint`, `symbol`, `null`, `undefined`, `unknown`, `never`, `object`,
`void`), `true` / `false`, the `readonly` operator or modifier, `?`, a string literal, a numeric literal without a
letter, a prefix minus, an array, tuple, optional element, union, intersection, parenthesised or indexed access
type, a type literal and its property, method, call and index signatures, a function type and its parameters, a
type reference's arguments; and every identifier in it (property, method, parameter, tuple member name, a type
reference's name) spells one of those keywords or `readonly`. Anything else names something: `any`, a bigint
literal, a numeric literal with a letter (exponent, `Infinity`, `NaN`), a template literal type, a rest element or
rest parameter (`...`), and every construct that prints a word of its own: `typeof`, `keyof`, `unique`, `infer`,
`extends` (conditional, type parameter constraint), `in` (mapped), `new` (constructor type, construct signature),
`is` / `asserts` (predicate), `get` / `set`, `import(…)`, `this`, a type parameter.

**Truncation.** Even with "no truncation", `TypeToStringEx` cuts at 2,000,000 bytes and ends the text with `...`,
which the regex catches. The tree has no such cut, so the new code keeps the answer with a length check on the
printed text (at or over the printer's limit → `any`). Without it a huge type would ship cut in half.

**Node builder flags.** `TypeToStringEx` with `NoTruncation` passes the node builder `NoTruncation` plus
`IgnoreErrors` (a fixed set of seven `Allow…` bits). The node builder's flag type sits in an internal package the
shim does not re-export, so the call passes those bits as an untyped constant; the probe compiled and built the same
trees this way. Name the constant and say which flags it mirrors.

**Bare arrow parameter, on the tree.** For `x => …` the parser makes the parameter start where the arrow starts (or
where its `async` modifier list ends); for `(x) => …` the parameter starts after the `(`. The printer's own test for
a parenthesis-free head (`canEmitSimpleArrowHead`) uses the same position equality. Probe over eight shapes (bare,
`async` bare, parenthesised, `async` parenthesised, comments inside and around): the position rule and today's text
rule agree on all of them, and the position rule is also right on `/*(*/ async x => x`, where the text rule fails.

**Corpus reach.** `packages/run-types` credit card formats declare `CardNetwork = (typeof CARD_NETWORKS)[number]` at
module level, so a pure fn that names it copies a `typeof`: the output comparison corpus likely reaches this path.
The Go tests below are the main proof either way.

### Rules and decisions in force

- Code style, reading source code: "Code mion generates: never read it back. Keep the fact (a name used, an
  import, a type) when writing it." This rules out moving the error-key regex into a test as well.
- A removed thing leaves no trace: `ScanErrorKeys`, `ErrorKeysForParams`, `ErrorKeysFor`, `EveryErrorKey`, the
  error-key regex, `namesNothing`'s regexes and both text versions of the arrow check go with no alias, no note,
  no test naming them.
- Area A: no prior discussion with the owner beyond the umbrella's table line: "each format declares its error
  keys; a test checks they match what it emits".
- Owner (umbrella, 2026-12-19), area B: replace the word scan by a visitor over the type itself. "Today a property
  name counts as a name, so a `{a: 1}` type falls back to `any`. Keep that answer here; lifting it is its own
  decision." This part keeps every one of today's answers in the table above, the odd ones included
  (keyword-named properties pass, bigint and exponent literals and all template literal types fail).
- Owner: replace the parenthesis search by the arrow's own tokens.
- Umbrella: `tsannotate.Function`, `TypedFunction` and the typed copier stay (code mion did not write is read with
  the TypeScript parser); only the text searches go.
- Coordinator C18 (2026-12-20): one part and PR; output change limited to the broken `/*(*/ async` arrow becoming
  valid.
- Coordinator C24 (2026-12-20): the `artifactSignature` `strings.ReplaceAll` in `purefnindex/artifact.go` joins this
  part (area B). Its only behavior change: a string literal type that spells an alias and a dot is no longer
  rewritten in the published artifact.
- Coordinator C34 (2026-12-20): three `typeof` answers the walk gives differently from the old word scan are
  accepted, each pinned by a row: a string literal type holding `...`, a property name with no ASCII letter, a
  type past the node builder's elision.
- Coordinator C35 (2026-12-20), after review, overrides the design's parse below: mion never reads its own
  signature text back. The reader writes the published text itself when it reads the signature.

## Blockers

### A. Format error keys

- **The declared list could drift from the pushes.** A list written by hand next to the code is a second source.
  Solution: a test runs every format's validation-errors check over its samples and records each key at the
  writer, then asserts both directions: every pushed key is declared (a new push without a declaration fails), and
  every declared key is pushed by some sample (a stale declaration, or a branch the samples do not reach, fails).
  The second direction also replaces today's "samples emit at least one key" check.
- **The test must learn what was pushed without reading the text.** Solution: a test-only hook in the push writer,
  the same pattern as part 2's first-print hook in the node code: a package variable, nil in production, called
  with the key when set. The external test package reaches it through an export-for-test file. The tests that use
  it do not run in parallel (it is one global), and say so. Rejected: keeping the regex in the test (breaks the
  rule above); a recording method on the emit context (every push helper and its local wrappers would need the
  context threaded through; the number format's errors check ignores its context today, the string and datetime
  wrappers take none; about 30 sites changed for a test-only fact).
- **Keys must stay attributed per emitting format** (email lists the domain keys). Solution: the test sets the hook
  around one format's check at a time and records the key only, not the pushed `name`. Rejected: keying by the
  pushed `name` (moves `hyphen` / `maxParts` / `minParts` from `email` to `domain` in the generated file: an output
  change and a public type change, its own decision).
- **Where the declaration lives.** Solution: a mandatory method on the format `Emitter` interface returning the
  format's full key list. The compiler then forces a new format to declare, and the list sits next to the pushes.
  For the shared emitters the answer comes from the same Go data the pushes use: the temporal emitter returns the
  bound keys from the bound list its errors check loops over; the datetime formats reuse the shared bound key list;
  the collection emitter answers the same for Set and Map. Rejected: a map by format name in one file beside the
  samples (far from the pushes, enforced only by a test, and it is exactly the shape the samples file already
  has); deriving keys per params at compile time (no caller needs per-params keys).
- **Sample coverage no longer drives the generated keys.** Today a missing sample silently drops a key from the
  generated file. With declarations the generated keys no longer depend on samples, and the "declared but never
  pushed" direction keeps the samples honest. The samples stay as data in non-test code: they still feed
  `FormatSampledParams` and the coverage tests.
- **3h's node forms.** After 3h the structural formats' errors check is a node form, and the string method prints
  it. The hook sits in the push writer, which both forms reach, so nothing changes for this part. If part 5c1a
  turns the push writer into a node builder, the hook stays at the writer (or becomes a field on the push node); that
  is 5c1a's call, named in Out of scope.

Checked, no blocker: no emitted run-type output changes (the scan never ran during a compile, and no push changes);
no marker API (no paired `getRunTypeId` tests); no walk over run type kinds (the visitor rule does not apply); no
disk cache field; no TypeScript code change; the mock site checks keep the scratch context as is.

### B. Pure fn types

- **The printed text is still the output.** The node builder gives a tree but the shim has no printer, and the
  written text must stay byte for byte the checker's print. Solution: the decision walks the node, the text still
  comes from `TypeToStringEx`. Two builds of the same type, only for a `typeof x` naming an outside value, only in
  typed sessions: negligible. Build the node first and print only when it names nothing. Rejected: a shim patch to
  expose the printer (`third_party` is off-limits; a patch needs approval and buys nothing here).
- **Matching the printer exactly.** A walk over the checker's `Type` (flags, properties, signatures) would have to
  re-derive what the printer chooses: alias name or structure, `boolean` or `true | false`, quoted or bare property
  name, `E` or `E.A`. Any disagreement changes output. Rejected for that reason: the node builder's tree is the
  printer's own input, so it cannot disagree.
- **A kind the walk does not know.** The node builder can produce kinds the probe did not reach. Solution: unknown
  kinds answer "names something" (`any`, today's answer for any kind that prints a word), and the coverage test
  gives every type syntax kind, every keyword type kind and every member / literal kind the builder emits a row, so
  a new kind needs a decision.
- **The node builder's flag type is internal.** Solution: untyped constant (above). Rejected: patching the shim.
- **Output change.** `/*(*/ async x => x`-shaped inputs change, from broken to right, plus C34's three `typeof`
  answers. Every other input writes the same bytes; the output comparison tool confirms on the corpus.

Checked, no other blocker: other callers of both helpers (the copier's two call sites, `tsannotate`'s one), the
disk cache, the pure fn id, the published artifact, the part 3 / 4 / 10 drafts for shared files.

## Design

### A. End state: formats declare their error keys

- **Each format declares its keys.** The format interface gains one method returning every error key the format's
  validation errors can carry, sorted and without duplicates (the generator writes them in that order today). Each
  of the 18 emitter types answers its list; shared emitters derive it from the same Go data their pushes use.
- **The writer records, only in tests.** The push helper calls a test-only hook with the key when the hook is set;
  production never sets it and pays one nil check per push at emit time.
- **The generator reads declarations.** The per-format key union reads the registered emitter's declared list, not
  a scan. The generated file's key rows stay byte for byte the same; its header comment, which says the keys come
  from running the code over the samples, says instead that each format declares them and a test checks them
  against its own code over the samples. That header line is the only change in the committed file.
- **Gone:** the regex, `ScanErrorKeys`, `ErrorKeysForParams`, `ErrorKeysFor`, `EveryErrorKey`, the pairing test
  for the regex, and the `regexp` import from the `formats` package. `HasErrorKeySamples`, `SampledParams`,
  `ExcludedParams`, `SampledFormatNames`, the samples data and the scratch emit context stay.
- **The match test** (in the `formats` tests): for each registered format, run its validation-errors check over
  each sample with the hook set, union the recorded keys, compare with the declared list both ways. A panic in a
  sample fails the test (today it was swallowed as "no keys"; a sample that crashes its own format is a bug).
- **Per-params pins kept as hook tests.** Today's per-params cases (credit card names the format itself, integer
  only when true, float and isCurrency never fail, hostname IDNA and email RFC fold the length bound, IP and date
  version / format defaults) are real behavior pins. They move to the hook: run the check for the given params,
  compare the recorded keys. The unknown-format case goes with `ErrorKeysForParams`.

### B. End state: pure fn types judged on the AST

- **"Names nothing" is a walk over the type's syntax tree.** The `typeof` arm builds the type's node with the node
  builder (flags as for printing), walks it with `ForEachChild` and one switch on the node kind, and answers as the
  table above says. Identifier nodes pass only when they spell one of the type keywords or `readonly`; literal arms
  read the literal's kind (string passes, bigint fails, numeric passes unless its text holds a letter). The printed
  text is fetched only when the walk passes, and only used when it is under the printer's cut. The quoted-string
  regex, the identifier regex and the keyword word list used as a text filter go; the keyword set stays, now
  checked against identifier nodes.
- **"Bare arrow parameter" is one AST helper in `tsannotate`**, exported, used by `tsannotate`'s parameter
  annotation and by the copier: the parent is an arrow and the parameter starts exactly where the arrow's head
  starts (the end of its modifier list when it has one, else the arrow's start). No text slice, no `async` prefix
  check, no search for `(` or `)`.
- **Published signature aliases renamed on the tree** (C24). `artifactSignature` parses the stored signature as a
  type with the TypeScript parser the package already uses, visits it, and renames only the left identifier of a
  qualified type name (`T$a` in `T$a.Opts`, also inside `typeof` and `import` type queries if the reader writes
  them) whose text is a private alias, by splicing the public alias at that identifier's position (the copier's
  own "text edits at tree positions" pattern). String literal types and every other token are left alone. Same
  bytes for every signature that has no literal spelling an alias. Recommended over recording alias positions on
  `TypedPureFn` when the signature is read: that changes the artifact's stored row and the entry module type for
  one rename. Re-check: the shapes `signatureReader` writes an alias into (search its writes of `alias + "."`).
- Nothing else in the copier changes: `typeof` kept for local or global values, parentheses added around a
  printed type unless the parent is one, `(` and `: any)` around a bare parameter.

### Stages

Each stage is a green tree with its own commits; area A first, then area B.

1. (A) The method on the interface, each emitter's declared list (copied from today's generated rows, then each
   rewritten from the code's own Go data where one exists), and the hook in the writer with its test export.
   The match test and the per-params hook tests land here, beside the old scan, and pass.
2. (A) The generator reads declarations; regenerate the file (`pnpm miondevx core codegen errorkeys`): only the
   header comment changes. Its Go sync test reads the declarations.
3. (A) Delete the scan, its wrappers, the dead helpers, its tests and the `regexp` import.
4. (B) The shared bare-arrow helper; both callers switch to it; the comment-before-`async` test (it fails on main).
5. (B) The published signature's alias rename on the tree (C24), with its tests; `strings` leaves
   `artifactSignature`.
6. (B) The type-node walk replaces the word scan, with the row table and coverage test. While in review, a
   test-only copy of the old word scan runs beside the walk over every row and over every `typeof` the package's
   tests reach, asserting equal answers; deleted before merge (the same proof pattern part 5c2 uses for its scan).
7. Output comparison after the final rebase.

## Tests

Go, `formats` and the generator command (area A):

- The both-ways match test over every registered format (seen failing once on purpose: add a key to one declared
  list, watch "declared but never pushed" fail; drop one, watch "pushed but not declared" fail; restore). The
  per-params hook cases. Today's sample coverage tests (every format has samples, exclusions have reasons, no stale
  format name) stay.
- Generator command: the committed-file sync test, now against declarations; `--check` in CI is the exact guard.
- TypeScript: `packages/run-types/test/types/formatErrorKeysCoverage.test.ts` and the type tests over
  `FormatErrorKeys` pass unchanged (the rows do not change).

Go, `purefunctions` and `tsannotate` (area B):

- One row per answer in the facts table: the `typeof` of a module-level value ships either the printed type or
  `any`, exactly as today (each row's expected text written out). Includes the kept oddities, each named so a later
  decision can lift it: keyword-named property and parameter, bigint literal, exponent literal, template literal.
- Coverage test in the style of `TestTypedCode_EveryTypeNameKindHasARow`: every type syntax kind, keyword type kind
  and member / literal kind has a row (passes, names something, walked through); a sample type writes each one and
  the walk's answer matches the row. Break one row on purpose, watch it fail.
- Truncation: the length check answers `any` at the printer's limit (a unit test on the check itself; no 2 MB
  fixture).
- Bare arrow: `x => x`, `async x => x`, `(x) => x`, `async (x) => x`, `( /*c*/ x /*)*/ ) => x`, `/*c*/ x => x`,
  `async/*c*/x=>x`, and `/*(*/ async x => x` (wrong on main) through the copier; the same shapes through
  `tsannotate.Function`, output unchanged.
- Published signature (C24), in `purefnindex`: `TestArtifactSignature_ShipsOnlyPublicImports` passes unchanged;
  new rows: a string literal type spelling a private alias and a dot (`(a: T$a.Opts, b: 'T$a.x') => string`) keeps
  the literal; an alias inside a type query, an array, a union and a generic argument is renamed.

Both areas:

- No marker API involved: the `getRunTypeId` pairing rule does not apply.
- The output comparison tool after the final rebase, every emit mode and target: `SAME` expected (area A changes no
  compile path; area B changes only the broken arrow shape, which the corpus is not expected to hold). Any byte
  that moves is named in the PR; only the broken arrow becoming valid is allowed.
- `pnpm test` on a bootstrapped host.

## Docs

None, because the user-facing types and values in the generated file keep the same keys, no page describes how
they are produced, and typed pure fn output stays the same (the one change turns broken typed text into valid
text). The generated file's own header comment is updated by the generator.

## Fuzzing

None. Area A: no generated code changes, and the both-ways match test over the samples is the oracle. Area B: the
walk's oracle is today's word scan, used once in review over every row and test-reached `typeof` (stage 5), then
deleted; the space of printable types is small and enumerated by the coverage test.

## Out of scope

- The push writer building a node, a key field on the push node, and the format interface returning nodes for every
  format: 5c1a (3h hands the format interface to part 5c, now 5c1a).
- Attributing a key to the pushed `name` rather than to the emitting format (would move the domain keys off
  `email`): nobody; it changes a public type and needs the owner's decision.
- The `errorType` modes, which are mirrored by hand in the TypeScript `*ErrorType` unions (a comment on the push
  helper says so): not a text read of generated code, nobody in this umbrella.
- Lifting the kept typed-copier oddities (a property name counting as a name, keyword-named properties passing,
  template literal types and bigint literals failing): the owner's separate decision, no part owns it.
- `tsannotate.EmittedFunction` and every other text tool on mion's own output: part 8.
- The pure fn id's space squeeze (`purefunctions/hash.go`): stays, the owner's call (umbrella).
- Every other phase B text read: 5a1, 5a2, 5b1a to 5b1e, 5b2, 5c1a to 5c1c, 5c2, 5e, 5f. The contract test that fails
  on a `regexp` import: the umbrella's `Done when`, after the last phase B part.

## Limits

- The match test sees only branches the samples reach, as today. A new push in a branch no sample reaches and no
  declaration names would slip through until a sample reaches it; the "declared but never pushed" direction catches
  the opposite case. Effect on users: a key could be missing from `FormatErrorKeys`, as it can today.
- The typed copier still renders by splicing text edits into the developer's source span: that is reading the
  developer's code with positions from its own syntax tree, which the umbrella keeps.
- The kept oddities above still send some harmless types (`{a: 1}`, `10n`, `` `a${string}` ``) to `any` in typed
  pure fns.

## What shipped

Built as designed, stage by stage. Differences and details the design left open:

- Area A: the method is `ErrorKeys() []string`; `formats.ErrorKeyList` sorts and dedups a list. The temporal emitter
  derives its keys from `temporalBoundOps`, the date / time / dateTime / native Date emitters from `boundOps`
  (`boundErrorKeys`); every other emitter returns a literal list. The hook (`errorKeyHook`, in `emit.go`) and the
  samples reach the external test package through `export_test.go` (`SetErrorKeyHook`, `ErrorKeySamples`).
  `typefunctions/AGENTS.md`, which named the scan, now names the declarations and the match test.
- Area B, arrow: `tsannotate.IsBareArrowParameter(param)` compares the parameter's start with the arrow's head start.
  Only the `/*(*/ async x => x` shape changed (copier only; `tsannotate` was right on every shape).
- Area B, C24 + C35: the design's parse was built, then replaced after review (C35): it read mion's own text back.
  `signatureReader` reads each signature a second time with `public` set, writing every type through
  `TypeAlias(public)` (a type with no public entry keeps its private alias: such a row never ships), and stores it
  as `TypedPureFn.PublicSig`. `artifactSignature` ships `PublicSig`; a row read back from an artifact has
  `PublicSig` = `Sig`. Changed: a string literal type, a template literal's text or a quoted key spelling a private
  alias and a dot keeps its text (`TestSignatureOf_WritesThePublicSignature`).
- Area B, typeof: the walk (`namesNothing` over `typeNodeNamesSomething`) uses `Checker.TypeToTypeNode` with
  `typeNodeFlags`; the printed text is kept only under `printerCut`. The coverage test lists every kind with its
  answer; the node builder never builds `ParenthesizedType`, `QualifiedName` (a dotted name comes as one
  identifier, the `AllowQualifiedNameInPlaceOfIdentifier` flag) or `ThisType` (no enclosing declaration), so
  those rows say so; the test still checks the walk's answer for each of them on a parsed node of that kind.
- The old word scan ran beside the walk as a temporary check that panicked on any difference, over every `typeof`
  the Go tests and the full `pnpm test` reach (381 checks, 46 distinct types, no difference), then was deleted;
  it was never committed.
- Accepted output changes (coordinator C34), each pinned by a row: a string literal type holding `...` now ships
  the printed type (was `any`); a property name with no ASCII letter (`{é: 1}`) now ships `any` (was the printed
  type); a type past the node builder's 1,000,000-character elision answers `any`.

## Done when

- Every format declares its error keys through the format interface; the generator reads them; the committed
  generated file's key rows are unchanged (only its header comment changes) and `--check` passes.
- The both-ways match test passes over every registered format and was seen failing both ways; the per-params
  cases pass through the hook.
- No `regexp` import in the `formats` package's non-test code; the scan and the four helpers named above are gone
  with no trace.
- No regex, `strings.Contains` or text slice decides "names nothing" or "bare arrow parameter"; the old word scan
  and both text versions of the arrow check are gone, the test-only comparison copy too.
- `/*(*/ async x => x` in a typed pure fn ships `async (x: any) => x`.
- `artifactSignature` ships the public text the reader wrote, no `strings.ReplaceAll` and no parse (C35); a string
  literal spelling an alias stays as written (C24).
- The row table and the coverage test pass and were seen failing once on purpose.
- `go -C ts-go-runtypes test ./pkg/... ./cmd/...` passes; `pnpm run lint` passes; `pnpm test` passes on a
  bootstrapped host.
- The output comparison tool, full run after the final rebase: `SAME` (or only the broken arrow made valid, named),
  summary pasted in the PR description.
- The umbrella's line for 5d (with 5g folded in) is ticked `done (#PR)`, and this todo moves to
  `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own (docs: none touched, so the comments pass only).
