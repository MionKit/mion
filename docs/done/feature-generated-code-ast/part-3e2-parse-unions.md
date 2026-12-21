---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3e2: parse unions return nodes

## Size

`medium`: one PR in one area (the two parse union files plus tests), a pure conversion to the node builder part 2 added,
reusing 3a's full stop node form. No new abstraction, flag, diagnostic or shared helper; the walker and the family
switch are untouched (3e1 does both). The earlier planner called it "complex, borderline medium"; the facts below (no
shared helper reached, no text read added, every result reader already on the reader methods) put it at medium.

Final: medium, as planned. Two union files, one test file, one comment; no new production helper.

## Status

Part 3e2 of the `feature-generated-code-ast` umbrella, the second of three pieces of umbrella part 3e (parse).
Eighth in part 3's build order (coordinator's decision, 2026-12-20: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2
-> 3e3 -> 3c2 -> 3d -> 4, one part at a time). Waits for part 3e1 (parse core, node mode on for all eight parse
families), and through it for 3a (the full stop node form), 3h (the lifetime test as a table) and part 2 (the node
type, `codeBuilder`, the `RTCode` reader methods, the tree check). 3e3 (the typed-input parse walk) comes right
after this part, not beside it.

## Problem

Part 3e1 turns node mode on for the parse families and converts the parse arms, but leaves the union helpers
building strings: they read each member's code with `Src()` (printed at build time) and paste the text into their
own string, then hand the parent a text result. The output is right and the tree check passes, but the tree stops
at every parse union: a member's node is printed and thrown away, not kept as a child. Phase B (parts 5a, 5b) needs
to walk into union arms (the parse path pass alone is about 45% of `BenchmarkRender/all`, and union arms are full of
`\x00path:` placeholders), so every union helper that embeds a member must return a node that lists that member.

Tiny example, a parse of `Date | string` (an enveloped union, two arms that read one JSON kind differently). After
3e1 the `case 0:` arm holds the Date member's code as pasted text; after 3e2 it is a child node of the union node.
The generated JS is the same byte for byte.

## Context

### How parse unions are built today

All facts checked on main at 439e8e9, in `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **One entry.** The parse emitter's union arm calls the union parse entry, which reads the shared flat wire layout
  (the same layout JSON prepare and restore use, so wire shapes match) and picks one of two shapes:
  - **Enveloped** (the layout needs a discriminator: two arms decode one JSON kind differently, `Date | string`):
    the value is `[index, value]`; a `switch` on the index has one `case` per atomic member and `case -1` for the
    merged object arm.
  - **Not enveloped**: a labelled block `u0: { … throw }`. Atomic members first (grouped, then one try arm each),
    then object members (discriminated `switch`, or try arms, grouped where shapes match). All-object unions with a
    discriminant skip the label and switch directly.
- **The object arm** first rebuilds a source object: positional merged slots unpacked into a fresh object, or keyed
  sub-wrapped props (`[subIdx, value]`) unwrapped into a copy (mutate writes in place). These are leaf text: they
  embed no member code.
- **Where member code comes from.** Three producers, all returning `RTCode`:
  - the parse child compiler (through the walker's `CompileChild`, so a member may come back as a dependency call
    wrapped by the dependency path wrapper);
  - the compact object member compile (compact strategy: the keyed object parse plus post-constraints, inline);
  - the group's base parse (`emitParseBase`: the parse emitter with `baseOnly`, constrained children inline).
- **Where member code goes.** Exactly seven places paste a member's code, each as "binding, then the member's code
  with a `;` added if it does not end in `;` or `}`, then the assignment back":
  enveloped atomic `case`, single object member arm, discriminated `case`, the try arm, and the group try block (probe
  code, mutate code, base code). Two more places test a member's code for empty: the enveloped atomic `case` and the
  ungrouped atomic arm (empty means "no work, just take the value").
- **Fragment helpers.** Seven helpers return a string fragment that embeds member code, and their callers paste it:
  the enveloped object arm, the discriminated members `switch`, the try-members block, the try arm, the group try
  block, the grouped non-enveloped atomics, and the try object member arms. The union entry and the two shape
  functions return `RTCode`.
- **Leaf text that stays text.** Every other helper in the two files builds from the type alone and embeds no member
  code: sub-wrap unwrap and positional unpack, member key checks (strict key assertions, class serializer lookup),
  sub-wrap checks, wire pre-guards and direct guards, the base shape key walk, and the post-constraint predicates
  (format, contains, propertyNames; hoisted into context functions, which stay text in phase A, part 2's rule).
  The contains and propertyNames predicates inline a validate leaf check through the cross-family throwaway reader
  (`tryInlineLeafValidateCheck`), which already prints validate's node to text (part 2).
- **Order of side effects.** Local names (`idx`, `in`, `el`, `e`, `pr`, `u`, `sub`, `src`, `sw`), context items,
  dependency lookups (the mutate probe registers a cross-family `parseClone…` lookup) and diagnostics are all taken
  while the fragment is built, interleaved with member compiles. A group try attempt can fail after compiling
  (base parse not supported, or a predicate refused); its caller then falls back to one arm per member, and the
  names and items the failed attempt took stay taken. That is today's output and must stay so.

Re-check, by reading the two files: every `RTCode` producer call and every place its result is used. Counts on
439e8e9: 10 reads of a member's `.Code` (7 full-stop pastes, 2 empty tests, the 2 try arm call sites pass the text
in), 12 `RTCode{…}` literals.

### What 3e1 leaves for this part

3e1 (planned beside this part, to be re-checked when it lands):

- turns node mode on for all eight parse families at once (they share one emitter and one family options method);
- converts every parse arm in the parse core file, so the three member producers return nodes (or a text node of
  the dependency call);
- moves the 10 member reads in the union files onto the reader methods: `IsEmpty()` for the empty tests, `Src()`
  for the pastes. Union fragments then hold printed member text, which the tree check cannot see (part 2's
  documented "not caught" case: a child first printed at build time, then glued unlisted);
- adds parse shapes to the tree check run and both lifetime test shapes, a union group among them.

### Who reads what this part returns

- The union entry's result goes to two readers only: the parse emitter's union arm (returned to the walker, which
  reads through the reader methods since part 2) and the typed-input loose fallback in the typed wire file (a
  typed-input parse whose union has no typed layout parses through a temporary any local). On main the loose
  fallback reads `strings.TrimSpace(rtCode.Code)`; 3e1 moves it to `Src()`, and 3e3 may make it a node child.
- Every fragment helper is called only inside the two union files. Re-check: search the package for callers of each
  function in the two files. On 439e8e9 the only callers outside are the union entry (parse core and typed wire)
  and the direct wire guard (typed wire union, a string guard that stays text).
- No test reads a parse union result's `.Code` (re-check: search the package tests for `.Code` reads; the hits are
  diagnostics, typed restore and walker tests).

### Todo check (89007a1..6b7bacf)

3e1 (#878) landed as described above: node mode is on for parse, the member producers return nodes, the 10 member
reads in the union files are on `Src()` / `IsEmpty()`, and the loose fallback reads `Src()`. What differs:

- `parse_union_group.go` also prints the format check with `Src()` inside `emitPostConstraintPredicate` (3e1 prints
  it in place). It is a leaf predicate, not a member read: it stays text, part 5a's (coordinator, 2026-12-21).
- The member pastes match 3e1's `letChild` step ("let el = src;" plus 3a's full stop node form), so every paste
  goes through it; no new helper.
- 8 not-supported literals, not 12, carry text: `RTCode{Code: "", Type: CodeNS}` (7 in the union file, 1 in
  `emitParseBase`). The text results are the 3 shape returns.
- A union frame is lost in the lost-frame check today: a text result is a fresh text node at each `AsNode()`, so
  the frame the walker records is never the one the parent glues.

### Decisions that bind this part

From the umbrella and part 2: a node keeps its children, never a child's text pasted in; every decision and side
effect is taken at build time in today's order, the print only joins; phase A nodes hold `src` only, no new field;
spacing is the emitter's; context items stay text; the comparison tool proves byte identity.

From the coordinator for every part 3 piece:

- **Silent wrong output risk.** A helper that still reads `childRT.Code` reads `""` (no work) when it gets a node,
  and that slot silently drops out of the output. Every read of a result this part's helpers can return must be on
  the reader methods before they return nodes.
- **Shared helper convention.** A shared string helper converts with the first part whose walk reaches it and
  embeds a child: it gets a node-returning form, the old string form stays as a one-line printing wrapper for
  unconverted families (part 4 deletes every wrapper). Never edit a sibling family's call sites ahead of its own
  part. Each part moves the `.Code` reads it can reach. No mode-following builder (2026-12-20).
- **Statement join helpers** (coordinator's decision, 2026-12-20): 3a owns the node forms of `joinStatements`,
  `endStatement`, `addFullStop`, and 3b the trim step; this part reuses the full stop form, adds no copy.

### Options rejected

- **Pass the parent's `codeBuilder` into each fragment helper** instead of returning a fragment. Saves one glue node
  per fragment, but the group try attempt and the grouped atomics can fail after part of a fragment is built, and
  the caller then falls back: a shared builder would keep the failed attempt's text. Returning a fragment keeps
  today's "a failed attempt's string is dropped" exactly. The cost is one node per fragment, far below part 2's
  measured noise.
- **Return a bare node from fragment helpers.** `RTCode` (code type statements) matches every producer and
  `codeBuilder.code`, and validate's union arms already carry `RTCode` the same way.
- **Convert the leaf helpers too** (key checks, guards, predicates, unwraps). They embed no child; a text piece is
  the right node. Making them nodes adds nodes with no child to list. Phase B gives them fields where a parent reads
  them.
- **Merge into 3e1.** 3e1 is complex already; the earlier planner split along file lines so each PR stays short in
  a package that changes daily.

## Blockers

- **3e1 first.** Without node mode on, the tree check does not run on parse and the lifetime test has no parse
  tree. Solved: the owner decided node mode is on in 3e1 (2026-12-20), and the build order puts 3e1 right before
  this part.
- **Children printed at build time pass the tree check.** After 3e1 a union fragment pastes printed member text;
  the tree check's re-run cannot tell a pasted member from a literal. A member left pasted in 3e2 would pass every
  test. Solution, two checks:
  1. by construction: after this part the only member reads left in the two files are `IsEmpty()` (empty tests);
     the full stop decision reads its print inside 3a's full stop node form (below). Re-check with a search of the
     two files for `Src()` and `.Code`: the one `Src()` left prints a format check into a predicate (leaf, 5a).
  2. by test: each union shape compiled as its own root must be deep enough and lose no member frame (see Tests),
     so a pasted member fails.
- **The full-stop check reads the member's text.** Each paste adds `;` unless the member ends in `;` or `}`.
  Solution: 3a's "child plus full stop" node form (coordinator's decision, 2026-12-20): it lists the member as a
  child and writes the missing full stop computed from its print at build time; the later print reuses the kept
  text. This is a text read part 5a removes (the "ends with a statement" field). No new text read is added.
- **Readers of this part's results.** The union entry's two readers (above) must read through the reader methods,
  else the loose fallback reads `""` and a typed-input union with no typed layout silently loses its parse. 3e1
  moves it to `Src()`; re-check at the start of the build, and if it still reads `.Code`, move that one read in this
  PR (it is a read of this part's result, the coordinator's rule).
- **Side effect order.** Names, lookups and context items must be taken in today's order. Solution: keep every
  call where it is; only the writes change from `strings.Builder` to `codeBuilder` (text and children in the same
  order). Specific traps: the enveloped union builds the object arm before the atomic cases; the try arm takes its
  `e` name before writing; the group try block takes `e` after its inner block; the try-members block takes its
  label before its arms. The comparison tool catches any slip.
- **Not-supported returns.** The 12 literals that return "not supported" or an empty statement carry no node:
  write them without text (`RTCode{Type: CodeNS}`), as 3e1 does for parse core, so part 4's literal sweep finds
  nothing here.

None found beyond these. Checked: no shared helper is reached that embeds a child (class serializer lookup, loose
check gate, unknown-keys guard, strict key assertions, the validate leaf inline, `createFnInContext`, the parse
throw are all leaf text), so no other family's file or call site changes; no kind walk is added or changed (the base
shape key and post-constraint visitors stay one switch each, untouched); no marker API change; the disk cache stores
text only; no docs page.

## Design

### End state

- The union entry and both shapes return a node result. Every fragment helper that embeds member code returns an
  `RTCode` fragment (code type statements) plus its `ok`, built with `codeBuilder`: text pieces and member codes
  written in today's order; `wrapped` where a fragment only puts text around one child (the try-members label block,
  the group block's `if (guard) {…}` and `try {…} catch`).
- Each of the seven pastes becomes 3e1's `letChild` (the binding text, then the member as a child with its missing
  full stop), then the assignment. The two empty tests use `IsEmpty()`.
- The try arm takes the member's `RTCode` instead of its text.
- A fragment that may be empty (grouped atomics with no atomic member) returns no node; `codeBuilder.code` skips it,
  as the empty string was skipped.
- Leaf helpers stay string builders; their output is a text piece of the fragment.
- No other file's production code changes.

```go
// enveloped atomic case, after: names taken now, the print only joins
body.text("case ", strconv.Itoa(member.OriginalIndex), ": {")
if childRT.IsEmpty() {
    body.text(v, " = ", v, "[1];")
} else {
    // ... rawVar taken here, as today
    body.letChild(elVar, inVar, childRT) // 3e1's step: the binding, then 3a's full stop node form
    if checkMemberKeys { body.text(emitParseUnionMemberKeyCheck(...)) }
    body.text(v, " = ", elVar, ";")
}
body.text(" break;}")
```

### Stages (commits; each leaves the tree green and the output unchanged)

1. Run the add-diagnostic checklist (the emit arms change shape, not behavior). Re-check against main that 3e1
   landed as described: node mode on for parse, the union files' member reads on the reader methods, the loose
   fallback reading `Src()`.
2. Fragment helpers in the group file (group try block, grouped atomics, try object member arms) and the try arm
   return fragments; their callers write them as children.
3. The union file: enveloped shape and object arm, discriminated switch, try-members block, non-enveloped shape,
   the union entry; the literals written without text.
4. Tests (below). The comparison tool after the final rebase: zero bytes changed, every emit mode and target.

Shipped: stages 2 and 3 as one commit (the fragment helpers call each other across the two files), the tests as
the next.

## Tests

- **Existing tests unchanged.** The parse union, strategy, recursive, typed wire and kind coverage tests compare
  generated text; output is byte-identical, so no assertion moves. The tree check runs on every node-mode `Compile`
  in the package tests (part 2's `TestMain`), now over union trees that list their members.
- **Lifetime test, union shapes.** The parse lifetime row's dump (`parseDump`) gains one union per shape as a `root`
  property, so all 8 parse families (clone, mutate, compact, member key checks on) and every variant check its trees
  are freed. The package's parse union fixtures are inline per test, so the dump builds its own:
  - enveloped with one object member (`paired`, already there): `case -1` is built;
  - discriminated object members: enveloped (`uDiscEnv`), all objects (`uDisc`), beside an atomic (`uDiscMixed`);
  - non-discriminated object members (`uTryObjs`): a lone first member (try arm, mutate probe), then a same-shape
    run (group try block, mutate probe); enveloped (`uTryEnv`): the try-members block;
  - two arrays of one base shape, other formats (`uArrGroup`): grouped atomic try block; one formatted array
    (`uArrTry`): ungrouped atomic try arm.
- **Three checks per union shape** (the guard against a pasted member): `TestParseUnionNodes_ListTheirMembers`
  compiles each shape as its own root (each holds object or array members), per parse family:
  - the deepest node is at least 4 below the root (union, arm, member, member's child);
  - the parse families sit on the lost-frame list for that test only (these shapes hold none of parse's other
    drops), so a pasted member compiled through the walker fails as a lost frame;
  - every glued node first printed outside any print (a full stop check, or a paste) must be in the tree or a
    hoisted ctx fn body. This catches the group try block's bases, which compile inline with no walker frame.

  A pasted object or array member fails at least one; a pasted scalar member (a text node) is not caught. On main
  every shape is 1 deep; after this part 4 to 8. Seen failing on purpose, each restored: one discriminated case
  pasted with `Src()` (lost frame; with the list off, depth 3), the group probe base pasted, the group mutate base
  pasted (both: glued node not in the tree).
- **Comparison tool**: zero bytes changed vs the base, every emit mode (`code`, `functions`, `both`, `ts`) and
  target, run locally after the final rebase; its summary goes in the PR description.
- Every `typefunctions` and resolver Go test passes; the JS suites pass on a bootstrapped host.
- No marker API change, so no paired `getRunTypeId` tests.

## Docs

None: generated output and user-facing behavior stay the same.

## Fuzzing

None new: the comparison tool is the oracle for byte identity; the existing parse fuzz lanes run unchanged.

## Out of scope

- Parse core arms, node mode on, the dependency path wrapper, the base walk, the member reads on the reader methods,
  the parse lifetime shapes: part 3e1.
- The typed-input parse walk (prologue and expression pair, typed union arms, loose fallback, tuple build, index
  loop, compact object build): part 3e3. Whether the loose fallback takes the union's result as a node child is
  3e3's call.
- The full-stop check on a member's text, the member key check and guard text, the post-constraint predicates as
  fields: part 5a.
- The `\x00path:` placeholder in every union throw and hoisted predicates as ctx fn nodes: part 5b. Context items
  as reference nodes: part 5c.
- Deleting `RTCode.Code`, the reader fallbacks and the family switch: part 4.
- Types on union nodes (the try arm's `: any` annotation): part 7f.

## Limits

- Leaf text (key checks, guards, unwraps, predicates) stays text inside the union's nodes until phase B: a walk over
  the tree sees them as literal pieces.
- Hoisted post-constraint predicates are context functions, text in phase A: the tree does not reach their bodies.
- The tree check cannot see a member printed at build time and pasted; the union shape test catches it per shape
  tested, not for every union the suites compile.

## Done when

- Every helper in the two parse union files that embeds member code returns a node fragment listing that member,
  and the union entry returns a node; leaf helpers stay text.
- The only member reads left in the two files are `IsEmpty()` (one `Src()` prints a format check into a leaf
  predicate, 5a's); members with a full stop go through 3a's form; no `.Code` read and no text `RTCode` literal is
  left there.
- The union entry's readers outside the files read through the reader methods.
- The lifetime test covers the union shapes above, with the depth, lost-frame and build-print checks, each seen
  failing on a pasted member.
- The comparison tool shows no byte changed vs the base, every emit mode and target, summary in the PR description;
  all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
