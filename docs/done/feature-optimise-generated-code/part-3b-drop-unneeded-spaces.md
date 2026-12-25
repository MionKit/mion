---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 3b: no space and no `;` the parser does not need

## Size

`complex`: one PR, mostly Go (the code node package, every type function emitter and format package, their pins),
plus the JS test checks that read generated code (the generated-code oracle and the typed strip parity check), which
move from text patterns onto the parser first. It adds one fact to the code node (a child printed without its final
`;`), one rule every template follows, and two checks. The edits are many but one rule applied by hand: about 1,300
template strings in about 80 Go files and about 1,000 pin strings. Each family is its own commit and leaves the tree
green. At the top of `complex`: the check rewrite is test code on one model (ask the parsed program, never the text),
about eight checks in two JS files and one Go test. A split was weighed and rejected: the checks are this part's
safety net and must change before the first template does (they read today's spaces), and the spacing checks can only
be turned on once every template follows the rule, so a first PR alone would ship either unguarded or unchecked.

Final size: as estimated. What differed:

- Node package, templates and pins are one commit, not one per family: every body mixes families (a validate body calls
  a format helper), so no family's pins hold until all are edited. The checks that hold the rule are the next commit.
- The oracle's spacing rule is part of `GC-TERSE`. `GC-ACCESS` folded into `GC-PARSE`.
- The checks moved to the parser in three commits, one per file group.
- No piece fact: the printer looks at the text after a child and leaves out the child's final `;` before a `}`.
- A binary `+` or `-` keeps no space beside a child: only a same-sign pair does.
- Format params have two spellings: readable in converted source, compact in a generated schema doc.
- The `h/` class handler text prints its types and presence tests through the shared printer, so those are compact now;
  the rest of its text waits for part 7.
- Two more spaces must stay: between the TS-only `!` and `=` (`a! ===b`, else it reads as `!==`), and beside the word
  operators (`(a) as T`, `f(a) in b`), where the template cannot see its child's last character.
- The compiled output cache got a new version number.

### Measured

Text of every body (code row) or factory (ts rows), main at 2910d1c (part 5 merged) against this part:

| Row                | Bodies | Before    | After     | Less           | Droppable left | `;` before `}` |
| ------------------ | ------ | --------- | --------- | -------------- | -------------- | -------------- |
| run-types/code     | 7,158  | 2,562,049 | 2,391,687 | 170,362 (6.6%) | 1,916          | 11,760 to 0    |
| run-types/ts       | 7,206  | 3,516,458 | 3,263,820 | 252,638 (7.2%) | 7,550          | 11,760 to 0    |
| rpc-router/scriptc | 984    | 456,805   | 427,787   | 29,018 (6.4%)  | 508            | 1,670 to 0     |

"Droppable left" is the edge rule's cost: beside a word that takes or follows an expression, a template cannot see
whether its child starts or ends with a bracket or a quote (`return (`, `(v) as T`, `v[0] instanceof`).

- **Same tokens.** All 132,526 files of the full `output-compare` corpus were compared token by token, body strings read
  as code: 78,061 files differ, and the only token gone is a `;` before a `}`. The code the Go suite prints (80,907
  before, 80,920 after) says the same: none only in the old set, and the 11 only in the new one come from new tests.
- **Same behaviour.** `behaviour-compare`: 184 types, 10 of 10 variants, 8,211,116 calls a side, no difference.
- **Render cost.** `BenchmarkRender`: about 19,770 to 19,796 allocations a run (+0.1%), same memory, same time within
  noise (4.6 to 5.5 ms).
- **scriptc suites.** 9,020 tests, 5,868 passed in the binary, plus 101 of 109 with fixed tuples. The rest are the
  skips already listed; none was added.

## Problem

In emit mode `code` each type function ships as a body string the runtime turns into a function with `new Function`,
so no bundler ever minifies it. The emitters write that code as readable JS, with spaces nothing needs:

```js
// today (a validate body, part 3's output)
if (typeof v === 'object' && v !== null) {for (let i0 = 0; i0 < v.a.length; i0++) {if (!(typeof v.a[i0] === 'string')) return false;}} else {return false}
// after
if(typeof v==='object'&&v!==null){for(let i0=0;i0<v.a.length;i0++){if(!(typeof v.a[i0]==='string'))return false}}else{return false}
```

- Spaces around operators and after punctuation: `x = y`, ` === `, ` && `, `if (`, `) {`, `} else {`, `, `, `: `.
- A `;` right before a `}`: `return false;}`, `x = 1;}`, `throw e;}`.
- In the typed print (emit mode `ts`, target scriptc) the types too: `(v: any, ...rest: any[]) => T_x`, `A | B`,
  `{a: number; b?: string}`, `: T` annotations.

After this part a generated body keeps a space only where two tokens would merge without it. Behaviour stays the
same; only the text of generated functions changes. Tests are the safety net (owner, on the umbrella).

## Context

### How the output is built today

- One factory tree per type function, printed once as JS and once as TypeScript; a type is a node of its own, printed
  in TypeScript only. Nothing reads printed code back: every decision is taken on nodes (umbrella rule, and the code
  style rule "never a regex or text search to read or change source code").
- A node is a text leaf, a value read (accessor), a hoisted declaration or a reference to one, a typed construct
  (annotation, cast, `!`, `_`, type arguments, function), or glue: text pieces, each followed by a child. The emitters
  build glue from Go string templates (`"if ("`, `" === "`, `") {"`), so almost every space lives in a template.
- The node package's own printer writes a few spaces: the declaration (`const name = value`, the class serializer slot
  pair `let a, b = -1`), the types (`, ` between items, `: ` before a type, ` | `, `) => `, `; ` in an object type,
  ` is `), the cast (` as `, ` as unknown`). The function construct already prints `function Name(a,b): R{…}`.
- A node knows how its print ends (`;`, `}` or other), read from the last byte of the text a builder was handed (the one
  text check behind the facts). Statement children are joined by the full stop rule: a `;` unless the child already
  ends in `;` or `}`. Part 3 removes the older rule that also wrote `;` after `}`.
- Where the gain is: emit mode `code` and the `code` string of modes `both` and `ts`. In mode `functions` the factory is
  a real function in a module, which the user's bundler minifies anyway. The typed print is read by a compiler only.

### Checked against main (cf93fb9, parts 3 and 4 merged)

- The corpus grew. Measured on the text of every body (code row) or factory (ts rows), with the token rule below:

  | Row                | Bodies | Bytes     | Whitespace | Droppable | `;` before `}` |
  | ------------------ | ------ | --------- | ---------- | --------- | -------------- |
  | run-types/code     | 7,132  | 2,549,380 | 230,337    | 159,600   | 11,720         |
  | run-types/ts       | 7,180  | 3,499,894 | 338,388    | 247,212   | 11,720         |
  | rpc-router/scriptc | 984    | 456,805   | 39,645     | 27,856    | 1,670          |

- 2,020 string literals of 83 emitter files hold a space or `;}`.
- Part 3 added `GC-TERSE` to the generated-code oracle: the two spacing rules join it.
- Scope, size, part order and owner decisions: no change.

### What was measured (main at 41916c1)

How to re-check: build `mion` from main (`pnpm miondevx core build`), run its `compile` verb on `packages/run-types`
with the comparison tool's flags for the `run-types/code` and `run-types/ts` rows (`--only-data-types=false`,
`--pattern-sample-count 0`, `--emit-mode code` or `ts`), parse each generated module with the TypeScript parser, take
each entry's body string (code row) or its `createRTFn` factory (ts row), and scan it with the TypeScript scanner. A
gap between two tokens is needed when both sides are word characters (letters, digits, `_`, `$`, any non-ASCII), or it
splits `+ +`, `- -`; every other gap is droppable. A `;` token right before a `}` token is counted apart.

| Row                        | Bodies | Bytes     | Whitespace | Droppable           | `;` before `}` |
| -------------------------- | ------ | --------- | ---------- | ------------------- | -------------- |
| run-types/code             | 6,362  | 2,042,959 | 204,056    | 145,762 (7.1%)      | about 9,000    |
| run-types/ts (factories)   | 6,289  | 2,913,439 | 284,213    | 210,563 (7.2%)      | about 9,100    |

- Of the code row's droppable bytes, part 3 takes the newlines (about 5,300 gaps), the space before the root `return`
  (1,531) and the class serializer lookup's inner spaces: about 130 KB (6.5%) is left for this part.
- Biggest spots (code row, bytes): ` = ` (about 30,000), a keyword before `(` (`if (` 10,253, `for (` 1,264, `switch (`,
  `catch (`), ` && ` (about 11,000), ` === ` and ` !== ` (about 22,000 with their right side), `) {` (5,695), `; ` before a
  word (10,067, part of it part 3's), `} else` (3,359), `, ` (2,700), `: '` (1,662).
- The declaration printer alone: 6,732 hoisted lines with a value, 13,462 bytes of ` = ` (about 10% of the gain from one
  line of the printer).
- The ts row adds about 65 to 70 KB of spaces inside types (`: T`, `) => `, ` | `), part of it in the factory header
  that part 6 removes.
- `;` before `}`: in the code row 8,521 sit at the end of a block, after a `return` (2,959), an expression statement
  (2,797), a `throw` (2,126), an `if` (374), a `break` (178), a `continue` (68); 19 are empty statements, which part 3
  removes. Only 82 template strings hold `;}` inside one string: nearly all of them are a child's `;` followed by its
  parent's `}`.
- The source: of 5,631 string literals in the type function emitters and format packages (Go AST count, test files
  out), 1,898 hold a space, in 79 files; most are templates, the rest error messages, diagnostics and comments in
  strings. Test files: about 1,000 literals spell generated code with spaces (`if (`, ` === `, ` = `, `) {`).
- Spaces left by the edge rule below (a keyword template before a child: `return (`, `return [`, `return {`,
  `return '`): about 2,300 bytes in the code row, less after part 3 drops the parentheses around return values.

### Decisions and constraints

- Own part after part 3 (owner decision on the umbrella): "Part 3's planner found ~135 KB of unneeded spaces … Add a
  part for it?" answered "Own part after 3". It also takes umbrella entry 6 "types are written with spaces".
- Output may change; tests are the safety net; the heavy end-to-end lane runs on every PR of this feature (owner).
- A change to a type or a cast runs the scriptc suites, with no pinned count raised (umbrella). This part changes the
  spelling of types, never a type.
- Never touched: pure fn bodies (user code, its hash is the pure fn id), the text inside a string, a regex or a template
  literal (error messages, quoted user names and literals), which file a function or type lands in.
- No regex or text squeeze over code, printed or template (code style rule; its own example is `'a  b'` turning into
  `'a b'`). Every space goes where it is written.

### Neighbour parts

- Parts 1, 2 and 3 come before and are merged: this sweep runs over their templates once. Part 3 leaves the template
  spaces except the ones its entries name, removes every newline and every empty statement, and the `;` after a block.
- Part 4 (hoist per-call functions, share equal hoisted lines) comes after: it moves template text into hoisted
  functions; the text keeps this part's spelling, and the checks below hold it to the rule.
- Part 5 (never compile dropped work): no overlap.
- Part 6 (types) comes after: it changes and removes types (the factory header among them); they print through the type
  printer this part makes compact.
- Part 7 (nodes for what is left as text) comes after: its arrow and method forms of the function construct print with
  no spaces (`(a,b):R=>body`), as the function form does after this part. The `h/` class handler module's own text is not
  touched here: it is TypeScript compiled by scriptc, never shipped, read when a scriptc build fails, and part 7 rebuilds it
  keeping its line layout.

## Preconditions

Parts 1, 2 and 3 merged. Part 3 matters most: with no newline and no empty statement left, the only `;` before a `}`
ends a real statement, and the only whitespace left is spaces.

## Blockers

**No tool can squeeze a template safely.** A template is a fragment of JS: it may open a quote another piece closes, or
hold an error message (`'Unknown key '`). A build-time squeeze over template text, a codemod over the Go literals or a
pass over the print would each have to guess what is code and what is text, the exact failure the code style rule
records. Solution: every template is edited by hand at its source, by the gap rule below, family by family. The checks
prove nothing was missed; the token comparison proves nothing changed meaning. Rejected: the printer owning all spacing
with templates emitting tokens (that is every template rewritten as nodes, much more than part 7 does, for the same
bytes); a printer-time squeeze (reads printed code).

**Token merging.** `return v`, `typeof v`, `else if`, `k in v`, `v instanceof Date`, `new Set`, `let i0`, `const x`,
`a - -b`, `a + +b` need their space; dropping one can still parse (`returnv` is a name) and only fail at run time, on
the one path that runs it. Solution, the gap rule, decided on the template's own text only:

- Inside one template string, a space stays only between two word characters, or in `+ +`, `- -`, `/ /` (a comment
  start), `< !--` (an HTML comment start in a script), a digit followed by `.`. Text inside quotes, a regex or a template
  literal is not code: every character stays.
- At a template's edge, next to a child: a space stays when the template's edge character is a word character. The
  child may start or end with a word character (`return ` before `v`, `" in "` after `k0`).
- Rejected: a "starts with a word" node fact so `return ` could drop its space before `(`, `[`, `{`, `'`. It is a second
  fact on every constructor for about 2,300 bytes (0.1%), fewer once part 3 drops the parentheses around return values.

**The `;` before a `}` sits in the child, the `}` in the parent.** A child statement ends with its own `;` (its template,
or the full stop rule), then its parent writes `}`. Editing templates cannot reach it. Solution: the
printer looks at the text a builder was handed right after a child. When it starts with `}`, the printer walks the
child's right edge and leaves out its last `;`, in both prints. The function construct always prints its body this way (its `}` is fixed).
The child itself is unchanged and prints the same anywhere else. A `;` and `}` inside one template string are edited by
hand (82 strings). Safe by ASI: a `;` before `}` ends a statement or is an empty statement; part 3 leaves no empty
statement, and its oracle forbids one. This reads the first byte of a text a builder was handed, beside the last byte
that sets the end fact. Rejected: a
block helper called at every block site (about 150 sites, and a new one forgets it); the joiner writing `;` only
between statements (templates glue a statement after a child as text, `head` then `return true`, and a missing `;`
before a statement starting with `(` merges into a call without a parse error); a printer that drops a pending `;`
when it next writes `}` (decides from the print, and a node would print differently by position, which part 7's span
of a node relies on); building a trimmed copy of the child (the tree check's lost-frame check would see the frame
result missing from the tree, and facts read on the original would point at a node not printed).

**Test checks read printed code with text patterns.** They are this feature's safety net, and several spell today's
spaces. The JS generated-code oracle: GC-GUARD looks for `typeof x ===`, `typeof x !==` before a conversion and for
the envelope unwrap `x = x[1];`; GC-REBUILD looks for `Object.assign(`, `for (const k in o) {`, `o2[k] =` and
`k === '__proto__'`; GC-REGEXP for `new RegExp(` and the next byte; GC-ACCESS for a `.` followed by a quote or a digit
in the text with its literals blanked (a hand scanner, `stripLiterals`); GC-IDENTITY for `instanceof X`,
`.constructor === X` and `constructor.name`; GC-INJECT for the marker in that blanked text. The Go twin of GC-GUARD
(the MustValidateJson test) uses GC-GUARD's patterns. After this part GC-GUARD would fire on every decoder and
GC-REBUILD and the envelope check would go silent; the others happen not to depend on spaces but break the same code
style rule. Solution, stage 1: every one of them asks the parsed program (TypeScript parser in JS, the tsgo parser
the Go tree check already uses), on today's output, before any template changes:

- GC-GUARD: a conversion call (`new Date(x)`, `BigInt(x)`, `new Map(x)`, the envelope assignment `x = x[1]`, …) on a
  name is preceded by a `typeof` comparison, an `Array.isArray` call or a `.test` call on the same name.
- GC-REBUILD: no call of `Object.assign`; a for-in loop that writes its key onto another object holds the comparison
  of its key with `'__proto__'`.
- GC-REGEXP: every `new RegExp` takes a string literal written with double quotes (the token's own spelling).
- GC-IDENTITY: the right side of each `instanceof` is a built-in; each `===` against a `.constructor` read compares with
  a `cix_<id>.cls` read or `Object`; no `.name` read of a `.constructor` read.
- GC-INJECT: the marker is in no token but a string, template or regex literal.
- GC-ACCESS: each property access's name is an identifier. A body the old pattern caught does not parse, so GC-PARSE
  catches it first; the build checks whether GC-ACCESS can still fire on a parsed body. If not, it folds into GC-PARSE
  (its unit case then expects GC-PARSE) and the id goes, with no trace left.
- GC-TEXT (a byte scan for control characters) and GC-PARSE (`new Function`) read no code shape and stay.
- `stripLiterals` and its unit test go: nothing reads blanked text any more.

Each check gets the same verdicts as today over the nasty corpus and the secgen lane's seeds, and a broken-on-purpose
body for each, spelled with and without spaces, that it must catch. Rejected: making the patterns space-tolerant
(still a regex over generated code).

**Negative text pins go silent.** A Go `!strings.Contains(body, "x === y")` or a JS `not.toContain('if (')` over
generated code passes forever once the text it names is spelled without spaces. Solution: the first stage lists every
negative text assertion over generated code; each is rewritten to the new spelling in the commit that changes its text,
and broken once on purpose to see it fire. Positive pins get the exact new text, never loosened to a `Contains`.

**The typed strip parity check reads text.** The typed emit fuzz (TE1) strips the types of a typed module, then
normalizes both sides with patterns: drops the `import type` lines, the parentheses a stripped TS-only cast leaves
(only when the `(` does not follow a word character, `)` or `]`, so a TS-only parenthesis after `return` relies on
the space between them), the `_` of an unread name, every whitespace, `.ts` in import paths and the parentheses of a
lone arrow parameter, and masks the re-rolled `mockSamples` pool. Its sibling, the type module check, strips a module
and removes doc comments with a pattern. Solution, stage 1: TE1 compares the two programs on the parser, as the Go
tree check already compares a typed print with its JS print: parse the typed module as TypeScript and the `both`
module as JS, skip what only TypeScript has (type-only imports, annotations, casts and the parentheses around them,
`!`, type arguments), then compare node kinds, operators and leaf texts, allowing `_name` for `name`, a `.ts` import
path for `.js`, and the `mockSamples` entry's values. The type module check asks that every statement of the module
is a type declaration or a type import. The stripper is not needed for either. Same verdicts on today's output; its
unit tests fire on a broken module spelled with and without spaces (the existing `'v===1}return'` case among them).
Rejected: keeping the normalizer and relying on the edge rule to keep the space it needs (true, but the check still
reads code by text and breaks on the next spelling change).

**Pin churn.** Nearly every Go family test and pin spells bodies with spaces, and one golden file (the validation errors
body) holds a whole body. Solution: each family's commit updates its pins to the exact new text and regenerates the
golden from the test's own output. JS tests pin little generated text (a few `toContain` over `.toString()`, as
`cntEK(v) === 2` in the unknown keys test).

**Readable output.** Decided by the owner (part 0's done doc): no readable-output option. Generated code is one line per
body already, the docs playground runs its cache through Prettier before showing it, and whoever reads generated code
does the same.

None found beyond these. Checked: no runtime code reads generated bodies (the runtime only calls `new Function`), type
function cache keys are not hashes of their body, the docs playground formats what it shows, the bench pages take
their data from fresh runs.

## Design

### End state

- **The gap rule** holds in every template of the type function emitters and the format packages, and in the node
  package's printer: `const a=x`, `let a,b=-1` (part 7 later splits the pair), types `(v:any,...rest:any[])=>T_x`,
  `A|B`, `[A,B?]`, `{a:number;b?:string}`, `Map<K,V>`, annotations `:T` and `?:T`. Spaces between words stay
  (` is `, ` as `, ` as unknown`, `const `, `typeof `, `else if`). The type function emitters' AGENTS file states the
  rule in one line, so later parts write compact templates.
- **No `;` before `}`**: the printer leaves a child's final `;` out when the text after it starts with `}`; the function construct does so for its body; the 82 strings holding `;}` are edited by hand.
- **Two checks**, test-only parses of the print (the code style rule's one allowed shape):
  - The Go tree check scans the JS and TS print of every factory the Go suite renders and fails on a gap the gap rule
    does not allow, and on a `;` right before a `}`. A gap is allowed between two word tokens, in a same-sign pair, in
    `/ /` and `< !--`, after a number before `.`, after a keyword that takes an expression (`return`, `typeof`, `in`,
    `of`, `instanceof`, `new`, `throw`, `case`, `void`, `delete`, `else`, `do`) and before a word
    operator (`in`, `of`, `instanceof`, `as`, `is`): the edge rule's leftovers. Values such as `null` and `undefined` are not keywords here.
  - The JS generated-code oracle part 3 adds (beside the GC checks) gets the same two rules over every body, so the
    nasty corpus in `pnpm test` and the secgen lane hold them too.
- **Every test check over generated code reads the parsed program, not text**: the generated-code oracle's GC checks,
  the Go MustValidateJson twin, TE1 strip parity and the type module check.

### Stages, each a working step and its own commit

1. **Checks onto the parser**, one commit per file group, before any template changes: GC-GUARD and its Go twin, GC-REBUILD,
   GC-REGEXP, GC-IDENTITY, GC-INJECT, GC-ACCESS (or its fold into GC-PARSE), TE1 strip parity and the type module
   check, as in Blockers. Each: same verdicts on today's output, a broken-on-purpose case spaced both ways that it
   catches. Then list the negative text pins over generated code (Go and JS).
2. **Node package.** The type printer, the annotation, the declaration and the pair print with the gap rule; the cast
   keeps ` as `. A child and a function construct's body before a `}` print without the final `;`. Codenode unit tests; pins of
   TS-only text and hoisted lines updated. Umbrella entry 6 "types are written with spaces".
3. **Templates, family by family, one commit with stage 2** (see Size), with their pins: validate and
   validationErrors (the golden file); unknown keys (strip, errors, shared, refuse); JSON prepare, restore and compact; the clone and compact restore
   families; parse and its unions; the class serializer bodies; json schema, format transform, mock; the format
   packages (string, date and time, numeric, structural, the error calls). Error messages and quoted text keep their
   spaces.
4. **Checks on.** The tree check rule and the oracle rules, with unit tests that fire on a glued tree holding `if (`
   or `a;}` and pass on `return (`. Any leftover the checks find is fixed at its template.
5. **Proof.** A full `pnpm miondevx core output-compare` after the final rebase, then a throwaway script (scratch, not
   committed) compares, body by body, the TypeScript scanner's tokens of base and head: equal but for a `;` dropped
   before a `}`. Any other difference is a merge or a changed string: fixed. Rejected: keeping the token comparison as
   an output-compare mode (one use; later parts change tokens on purpose). The PR shows bytes before and after per row
   (code, ts, scriptc), and render time and allocations.

## Tests

- Go codenode: each type form prints compact, in a tree with nested function types and unions; a declaration prints
  `const a=x`; a child followed by `}` prints without its final `;` in both prints, deep on the right edge (glue in
  glue), while the same child prints its `;` alone; a child ending in `}` or in anything else is untouched; a function
  body prints without its final `;`.
- Go tree check: the new rules, with their fire and pass tests (stage 4). The existing checks (child prints, facts)
  learn it: the print of a child before a `}` is its own print minus the final `;`.
- Go MustValidateJson test on the parser: same verdicts per kind; its break tests still fire.
- Go suite: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`, every pin at its exact new text.
- JS: `pnpm test` on a bootstrapped host (it runs the generated code over every suite and the nasty corpus through the
  oracle); `generatedCodeOracle.unit.test.ts` proves each new or moved rule fires on a broken body spaced both ways,
  and that each moved check gives today's verdicts on the nasty corpus; the typed emit fuzz unit test (TE1 and the type
  module check, each with a broken module) and its lane.
- scriptc suites, full and `--fixed-tuples`, with no pinned count raised: types and casts change spelling only.
- The heavy end-to-end lane on the PR (label it at open time, see the PR readiness doc).
- The one-time token comparison of stage 5, its result in the PR.

## Docs

None expected: behaviour stays the same. The typed output sample on the configuration page is shortened and formatted
for reading and stays so. Any page or example that shows a generated function exactly as printed gets the new text;
search the docs content for printed bodies before opening the PR.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

No new lane: the oracle rules run in the secgen lane over generated types, and every fuzz lane runs the generated
functions, which is the behaviour oracle. The token comparison is the oracle for "same program" on the whole corpus.

## Out of scope

- The spaces and `;` part 3 removes (newlines, the root `; return`, the `;` after a block, the class serializer
  lookup's inner spaces): part 3.
- Types themselves (fewer casts, named types, `any` replaced): part 6, through the compact type printer.
- Arrow and method forms of the function construct, and the `h/` class handler module: part 7, printing them by this
  part's rule (the `h/` module keeps its line layout there).
- The `t/` and `w/` type modules, the entry module renderer, the pure fn modules and index: nobody. They are not type
  function bodies; the type modules are TypeScript only, read by people and compilers, and strip to nothing.
- Spaces after a keyword before `(`, `[`, `{`, `'` at a template edge: nobody (rejected above, about 2,300 bytes).

## Limits

- Mode `functions` gains little: its factory is minified by the user's bundler anyway; the gain there is the unminified
  dev build and the disk cache.
- A keyword template before a child keeps its space even when the child starts with punctuation (`return (`).
- The `h/` class handler module's own text keeps its spaces until part 7; what it prints through the shared printer
  (types, presence tests) is compact.

## Done when

- No generated body has a space the gap rule does not allow, nor a `;` right before a `}`, in either print: the Go tree
  check and the JS oracle prove it and fail on any later emitter that brings one back.
- The type printer, the declaration and every template follow the gap rule; the type function emitters' AGENTS file
  states it.
- No test check reads generated code by text pattern: the GC checks, the Go MustValidateJson twin, TE1 strip parity and
  the type module check ask the parsed program, each proven by a broken-on-purpose case; `stripLiterals` is gone.
- Every negative text pin over generated code is re-pinned and seen to fire.
- The token comparison over the full output-compare corpus shows no change but the dropped `;` before `}`.
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised; the heavy end-to-end lane passes.
- The PR shows bytes before and after per row and speed and allocations before and after, and explains the diff.
- The umbrella entry taken here (6, "types are written with spaces") is deleted from its list.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
