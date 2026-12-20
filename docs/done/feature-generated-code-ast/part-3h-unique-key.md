---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3h: unique key, carried as nodes through the structural formats

## Size

`complex`: one PR in one area (`cachegen/typefunctions` and its `formats` subpackage), but it moves part 2's node
type into its own small package so the `formats` package can build nodes, and adds an optional node capability to
the format interface. The unique key conversion itself is small (one file, about 340 lines).

Final size `complex`, as planned: 19 files, one PR, the node package move plus three conversion stages.

## Status

Part 3h of the `feature-generated-code-ast` umbrella (phase A, one family per PR). First part of part 3 (build
order 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4, one at a time). Waits for part 2
(node type, walker node mode, validate on nodes, tree check, lifetime test) and part 1 (the output comparison tool),
both done. Part 10 runs beside it (no shared files).

Owner's decision (2026-12-20): scope is option A. The node type moves into its own small package (`go fix -inline`
over a temporary alias, deleted in the same commit) so the formats package builds nodes; the structural formats get
node forms, and their string methods stay as one-line printing wrappers.

Shares code with siblings:

- **Every part 3 piece, through the node type.** Stage 1 moves the node type to its own package. The local
  constructor and builder names the families call stay as they are, so siblings' call sites do not change; only
  code that names the node type itself does (`RTCode`, the tree check and lifetime tests, a few walker lines).
  Coordinator's decision (2026-12-20): stage 1 is the first thing merged in part 3, so nobody rebases over the
  type move.
- **3a (validation errors) and 3e1 (parse core)** each read a format check at one site. This part does not touch
  those sites: they keep calling the format's string method, which for the structural formats becomes a one-line
  printing wrapper. When 3a and 3e1 convert, they read the format check through the node-or-text helper this part
  adds for validate.
- **3g (format transform, class handler and serializer, JSON composite)**: no overlap in code. The structural formats
  have no transform; the transform method is not touched.
- **Every later part 3 piece, through the lifetime test.** This part turns the lifetime test into a table, one row
  per family (coordinator's decision, 2026-12-20); each later part adds its family's rows.
- No other shared file with 3b, 3c1, 3c2, 3d, 3f beyond the node type.

## Todo check (2026-12-20)

Checked against main at c9f40eb (the commit that wrote this todo; no commit since touches its areas). Re-counted on
main: 18 `EmitValidateCheck` and 18 `EmitValidationErrorsCheck` implementations, 6 transforms; no `tsAnn`, `tsMark`
or `TypeRef` under `formats/`; the check readers are the ones listed in Context; only `formattedArray`,
`formattedSet` and `formattedMap` call the typed unique capability (`formattedObject` never does). No change to scope,
size or decisions. `gopls` cannot move a type across packages, so the move uses `go fix -inline`, Go's own AST
rewrite (coordinator, 2026-12-20).

## Problem

Phase A turns every emitter family from strings into `src`-only nodes. The umbrella lists "unique key" as a family,
but it is not one in the walker's sense:

- It returns no `RTCode` and compiles no child through the walker. It builds a JS string expression from a type,
  recursing over the type's children itself (array item, tuple slots, object properties, Set member, Map key and
  value).
- It runs only from the format checks: the structural formats (`formattedArray`, `formattedSet`, `formattedMap`)
  ask the emit context for a typed `uniqueItems` check through an optional capability. The format package glues
  that text into its own check text (`&&` with the length bounds, or `if (!(…)) <push error>`), and the family
  glues the format check as finished text into its node.

So converting only the unique key's internals builds a tree that is printed at once at the format boundary and
pasted in as text: the "string in a box" the owner rejected ("Wrapping today's finished string in a box gains
nothing: later passes need to walk the tree"). The later parts that need this tree could not reach it:

- 5c (reference nodes): the unique key writes type names (`T_x`) in its TypeScript-only spans. Imports must come
  from references in the printed tree.
- 7i (unique key types on nodes) and 8 (`tsAnn` / `tsMark` gone): the unique key is the only code in a format check
  that writes TypeScript text. One tree must print both JS and TS, so its nodes must be part of the family's tree.

Tiny example, scriptc profile, `typedInput`, `FormattedArray<{id: number, note?: string}[], {uniqueItems: true}>`:

```js
// validate body today, and after this part, byte for byte:
… && (new Set(v.map((uk0: T_item) => '{' + String(uk0.id) + ',' +
  (uk0.note === undefined ? '' : '+' + JSON.stringify(uk0.note)) + '}')).size === v.length)
```

Today the whole `new Set(…)` part is one string glued into validate's node. After: it is a node of validate's tree,
and inside it the object key is a node whose children are the `id` and `note` key nodes.

## Context

### How the unique key works today

- **Who asks.** `uniqueItemsCheck` in the structural formats asks the emit context for the typed check. It is called
  from 4 places: array and collection (Set, Map) formats, validate check and validation errors check each. Answer
  `""` means "keep the pure fn": the format then writes `<alias>(<arg>)`, where the alias comes from `UsePureFn` and
  the arg from the capability's second method (a typed Set or Map is copied to an `unknown` one under a scriptc
  workaround). A nil context (direct format tests) writes an inline IIFE.
- **When it is typed.** Only with the scriptc profile capability `typed-unique-items` and a typed input
  (`typedInput` variant), and only while a format check is being emitted (the context's format node, set around the
  format call). The copy argument needs the `CopiesTypedCollectionsToUnknown` capability. Off scriptc the output is
  the pure fn call.
- **The key walk.** One visitor (`uniqueKeyVisitor`, one switch on the kind, every kind listed, `panic` after: the
  repo's visitor rule) returns a key: an expression string plus "atomic" (every value is a primitive, which a Set
  compares by value). Three answers: a key, the empty key `""` (a type with one value, adds nothing to its parent),
  or refused (`ok == false`: keep the pure fn). A `visiting` set refuses a type already on the path (recursion).
- **Composites embed sub-keys.** Array: `'[' + v.map((uk) => <item>).join(',') + ']'`, or the length when the item
  key is empty. Tuple and object: the non-empty parts joined with `+ ',' +` between bracket literals; all parts
  empty gives the empty key. An optional property wraps its part in `(<access> === undefined ? '' : '+' + <part>)`.
  Set and Map: like the array over `Array.from`. Date: its time. Union of primitives and enum: a `typeof`-tagged key.
- **The three typed checks** (array, Set, Map) wrap the root key in `new Set(…).size === v.length` (or `.size`),
  with `''` standing in for an empty key; an atomic array item uses the array itself, an atomic Set member or Map
  key answers `true`.
- **Decisions on its own text.** The `""` tests on sub-keys (skip a part, constant key, length instead of map) test
  a fact the generator decided (one-value type), not code read back. With nodes they become "no node", decided
  without printing.
- **Order that output depends on.** Local names (`uk`, `uv`) come from the walker's counter, so the order of
  `NextLocalVar` calls is output. The array check and the array and Set keys take their name before recursing. The
  Map key takes both names before recursing and runs both recursions even if the first refuses. The Map check
  returns `true` on an atomic key before it walks the value (the value takes no names). A refused walk still burned
  its names, and the pure fn fallback follows with the counter moved. All of this stays, by keeping every decision
  at build time in today's order.
- **Type text.** The callback parameter types (`: T_x`), the Map pair type and the copy helper's `: T_x`,
  `<unknown>` are `tsAnn` spans (TS-only text wrapped in `tsMark`). `tsAnn` and `TypeRef` are pure functions.
  Phase A keeps them as text pieces inside nodes; 7i moves them to node types.

### How format checks reach the families today

- The format `Emitter` interface has three emit methods returning strings, `""` meaning "nothing": the validate
  check (an expression, 18 implementations), the validation errors check (statements, 18) and the optional
  transform (an expression, 6, none structural). Re-check: count the methods by name under `formats/`.
- Family readers, one each: validate (node family since part 2) wraps the check as text into its node
  (`(<base> && (<check>))`); validation errors (text until 3a); parse (text until 3e1); the format transform family
  (transform method only, until 3g).
- Other readers of the check methods: the format error key scan (runs the errors check on a scratch context, scans
  the text; part 5d replaces the scan), the resolver's mock site checks (runs the validate check for its
  diagnostics only) and about 75 direct calls in about 10 format test files.
- Only the structural formats embed anything built elsewhere (the unique check). Every other format builds leaf
  text from its params. No format writes type text (re-check: search `formats/` for `tsAnn`, `tsMark`, `TypeRef`).
- The `formats` package cannot import `typefunctions` (the reverse import exists), so it cannot name part 2's node
  type where it lives today.

### Part 2's node (the model this part follows)

A node is a print function or plain text, the children it prints, and its kept first print. Plain text `""` is no
node (nil). `RTCode` carries `Code` (text families) or `Node` (node families), read through `Src()`, `IsEmpty()`,
`AsNode()`. A builder writes text and child codes in order and glues them into one node listing exactly those
children. Every decision is taken at build time; the print function only joins. The tree check (package tests)
re-runs each print and asserts it prints exactly its listed children, the same text, never `""`. The lifetime test
asserts no node survives its `Compile` (weak pointers).

### Decisions that bind this part

- Umbrella: phase A nodes hold `src` only; no field, no optimisation, no scanner removed. Output byte for byte the
  same, proven by the part 1 comparison tool after the final rebase (its corpus covers every emit mode, `scriptc`
  and the option variants, so the typed unique key paths are in it; re-check in its doc).
- Umbrella: a node keeps its children, never a child's text pasted in. Logic stays in the emitters, in today's
  order. Spacing is the emitter's own; the join adds nothing.
- Coordinator's convention for every part 3: a shared string helper converts with the first part whose walk
  reaches it. It gets a node form, and the old string form stays as a one-line printing wrapper for callers in
  families not yet converted. Never edit a sibling family's call sites ahead of its own part. Move only the `.Code`
  reads this part needs onto the reader methods, no package-wide sweep.

## Blockers

- **Scope of 3h: decided, option A (owner, 2026-12-20).** The unique key's only way out is the format string
  interface (Problem).
  - Option A (chosen): the unique key builds nodes, and the structural formats hand them on as nodes through
    an optional node capability, so validate glues the unique check as part of its tree. Needs the node type in a
    package `formats` can import.
  - Option B: only the unique key's internals become nodes, printed at the capability boundary. Small, but the tree
    lives inside one call and no later pass reaches it, so 5c or 7i must do option A anyway. It leaves a child's
    text pasted in at the end of phase A.
  - Option C: drop 3h from phase A and fold the unique key into 7i, which then does option A plus types at once.
    Mixes a boundary change into a typed-output part, against "migration first, clean".
  - Why A: it is the only option that leaves the unique key reachable; no umbrella part names the format boundary
    today. B and C are rejected for the reasons above.
- **`formats` cannot see the node type.** Solution: move the node (type, text and glue constructors, `Src`,
  `Children`, and the builder core that writes text and child nodes) to a new leaf package under `typefunctions`
  that imports nothing from it. The type's old name goes (repo rule); the move runs `go fix -inline` over a temporary
  alias deleted in the same commit, never a text replace (owner's rule). `typefunctions` keeps its short constructor
  names and its `RTCode` builder (which reads `RTCode`) as calls into the package, so sibling call sites stay valid.
  Rejected: the node type inside `formats` (wrong owner: every family would import the format package for its node);
  an opaque `formats.Code` interface built through the emit context (a nil-context format test could not build one,
  and a later pass would type-assert back); a pieces list of strings and handles (the owner chose string-or-function
  nodes, and it would be a second node type).
- **The test hooks move with the node.** The tree check sets the first-print hook from `typefunctions` tests; once
  the node lives in another package that hook must be exported (still nil in production; its comment says tests
  only). The lifetime test's weak pointers name the moved type. The node's own unit tests move with it. Rejected: a
  second hook in `typefunctions` (two sources for one print).
- **Changing the format interface for all 18 formats would edit sibling call sites.** Returning nodes from the
  mandatory `Emitter` methods changes the reads in validation errors and parse (3a, 3e1), the error key scan, the
  mock site checks and about 75 test calls. Solution (the coordinator's convention): an optional node capability in
  `formats`, a node form of the validate check and of the validation errors check, implemented by the structural
  formats only. Their mandatory string methods become one-line wrappers printing the node form. Validate reads
  through a small helper: node form when the format has it, else a text node of the string method. Leaf formats
  are untouched (a leaf is text). Rejected: change the mandatory interface for every format (edits siblings' call
  sites and every format test, for formats that embed nothing).
- **These wrappers are interface methods, not shared helpers.** Part 4 deletes printing wrappers once their callers
  converted; these stay, because the error key scan, the mock site checks and the format tests call the string
  form by contract. Say so in the PR description's wrapper list so part 4 keeps them. Whether the format interface
  returns nodes outright is for 5c (reference nodes for format context items) to decide.
- **Silent wrong output (coordinator's warning).** A helper that reads `childRT.Code` directly reads `""` (a noop)
  from a node child, and the slot drops with no error. Checked for this part: the unique key and the structural
  formats never produce an `RTCode`; the only new node reader is validate's format splice, which already reads
  its base through the reader methods. Validation errors and parse keep reading the printed string. So no `.Code`
  read can meet a node from this part. Re-check: the converted functions' results are read only by the code listed
  here. The comparison tool is the proof.
- **A sentinel lives in `""`.** The format methods return `""` for "nothing"; the capability returns `""` for "keep
  the pure fn"; keys use `""` for "one value". Solution: each node form uses "no node" (nil), tested without
  printing. A non-nil node never prints `""`, so the string wrappers keep today's meaning.
- **Local name order.** See Context: keep each `NextLocalVar` call and each recursion where it is; print functions
  only join finished pieces and children.
- **The lifetime rule.** Format emitters are stateless registry values and keep no result. Solution: the lifetime
  test becomes a table, one row per family (validate's row from part 2 moves into it; coordinator's decision,
  2026-12-20), and validate's row gains a typed unique check, so a holder in the format path would fail it. Every
  later part 3 adds its family's rows.
- **Speed.** A few more nodes per structural format check, and the unique key's nodes on the scriptc typed path
  only. Part 2 measured node cost at about +7% of validate's own render; this is a sliver of that. No benchmark for
  this part.
- **`typefunctions` changes almost daily.** Keep the PR short, rebase often, run the comparison tool on the final
  rebased tip.

Checked, no blocker: no marker API change (no paired `getRunTypeId` tests); the visitor rule is untouched (the key
visitor and the capability switch keep one switch each); the disk cache and the JSON composite cache store text
only; no scriptc workaround changes (capabilities read where they are today); the generated error-keys file does
not change (the scan reads the same text).

## Design

### End state

- **Node package.** Part 2's node, same behavior, in its own package: text node (nil for `""`), glue, `Src`,
  `Children`, a builder over text and child nodes, a one-child wrap, the exported first-print test hook (it receives
  the node's print function), plus two tree-check-only reads, `Kept` and `Reprint`. `RTCode.Node` holds this type.
  `typefunctions` keeps its short constructors and its `RTCode` builder on top. The node comment keeps the lifetime
  and one-goroutine rules.
- **Typed unique items capability returns nodes**: the typed check (nil = keep the pure fn) and the pure fn's
  argument (a text node of the value, or the copy helper as a text node with its `tsAnn` spans). Both sides of it
  (typefunctions implements it, the structural formats call it) change together: no wrapper.
- **The unique key builds nodes.** A key is a node plus "atomic"; the empty key is no node. Leaves are text nodes of
  today's text. Each composite is glued with the builder: its literals and accessors as text, each sub-key as a
  child, so the object key lists its property keys, the array key its item key, the Map key its key and value keys.
  The part-joining helper glues the non-nil parts with today's separators; the constant-key helper answers a `''`
  text node for no node. Every decision (names, `visiting`, refusals, atomic answers) stays where it is.
- **Structural formats.** A node form of the validate check (length conditions as text, the unique check or the
  pure fn call as a child, `&&` between, in today's order) and of the errors check (`;` between, `if (!(` and
  `)) <push error>` around the unique child). The string methods print the node form. The nil-context IIFE stays
  text.
- **Validate** reads a format check through one helper (node form if the format has one, else a text node of the
  string) and glues it as a child in its splice, same text around it.
- Unchanged: validation errors, parse, format transform, the error key scan, the mock site checks, every leaf
  format, context items (text), `tsAnn` spans (text pieces).

### Stages (commits; each leaves the tree green and output unchanged)

1. Move the node type to its own package (`go fix -inline` over a temporary alias, deleted in the same commit); the
   tree check, lifetime and node unit tests follow; the lifetime test becomes a table, one row per family
   (validate's only, for now). The first thing merged in part 3 (Status).
2. The unique key builds nodes; the capability returns nodes; `uniqueItemsCheck` prints them for now. Key tests
   read "no node" for the empty key.
3. The structural formats gain the node forms, string methods print them; validate reads through the helper and
   glues the check as a child; the lifetime test watches a typed unique check; the descendant test (Tests).
4. Run the comparison tool after the final rebase: zero bytes changed, every emit mode and target, scriptc
   included; paste its summary and the wrapper list in the PR.

## Tests

- Go, existing, unchanged expectations: the typed unique items tests (array, Set, Map, atomic, unkeyable, untyped
  input, off scriptc, copy helper, rest tuple, Date element), the per-kind key test (reads "no node" for constant),
  every format test, the error key sample test, the resolver mock site tests.
- New, structural formats (Go, `formats/structural`): for each of array, Set and Map, validate and errors check,
  the typed unique check is a listed child of the node form. The existing format tests pin the printed text.
- New descendant test (Go, `typefunctions`): render validate for a scriptc typed `uniqueItems` array of objects; at
  the compiled-tree hook, walk the root's children, find the node that prints the `new Set(` check and below it the
  object key node with two children (the `id` and `note` keys). Proves the tree reaches the unique key, which the
  tree check alone does not (a child printed at build time and glued as text is invisible to it). Seen failing on
  purpose once: glue the unique check as text in one structural format, watch it fail, restore.
- Tree check: runs on every node-mode `Compile` already; it now walks into format and unique key nodes under
  validate.
- Lifetime test: turned into a table, one row per family (stage 1); validate's row adds the typed unique check
  (scriptc profile, typed input, array of objects and a Map of objects), both shapes. Later parts add their rows.
- Node unit tests: moved with the node, unchanged.
- Comparison tool after the final rebase, zero bytes changed (the proof of byte identity).
- No marker API change. Run the add-diagnostic checklist before editing `typefunctions/`.

## Docs

None: generated output and user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle; the generated-code oracle and fuzz lanes
run unchanged.

## Out of scope

- Validation errors and parse reading the format node as a child: 3a and 3e1, through the helper this part adds.
- Deleting `RTCode.Code`, the reader fallbacks, the family option, the walker's text mode, and shared-helper
  wrappers: part 4 (not the structural formats' string methods, which are interface methods; Blockers).
- The format interface returning nodes for every format, and format context items (pure fn alias, regex locals) as
  reference nodes: 5c.
- The error key text scan: 5d.
- Unique key type spans (`: T_x`, the pair type, the copy helper's types) as node types: 7i; `tsAnn` gone: 8.

## Limits

- Leaf format checks stay single text nodes, so a later pass sees them as one piece.
- Validation errors and parse still paste the printed structural format check until 3a and 3e1.
- The typed unique key runs only under the scriptc profile with a typed input.

## Done when

- The node type lives in its own package with no trace of its old name; the capability returns nodes;
  the structural formats have node forms and print them in their string methods; validate glues the format check
  as a child.
- The unique key builds nodes: composite keys list their sub-key nodes; the empty key is no node.
- All Go tests pass; the descendant test passes and was seen failing; the lifetime test is a table, one row per
  family, and validate's row watches a typed unique check; `pnpm test` passes on a bootstrapped host.
- The comparison tool, run after the final rebase, shows zero bytes changed in every emit mode and target, scriptc
  included; its summary and the wrapper list are in the PR description.
- The umbrella's line for 3h is ticked `done (#PR)`, and this todo moves to `docs/done/feature-generated-code-ast/`
  with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
