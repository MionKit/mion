---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5c1a: hoisted declarations as nodes, formats return nodes

## Size

`complex`: one PR in one area (`cachegen/typefunctions`, its `formats` subpackage, one recorder in the resolver), but
it adds two node kinds every later part builds on (declaration, reference), changes how every hoisted line is
registered (about 27 sites), turns hoisted function bodies into child nodes, and changes the format interface (42
format methods return nodes). Output stays byte for byte the same.

## Status

Part 5c1a of the `feature-generated-code-ast` umbrella, phase B. Part 5c1 was split in three by its planner
(2026-12-20, C20), after the coordinator added the format interface and the factory level to 5c1 (decision C19):

- **5c1a (this todo):** the declaration and reference node kinds; every hoisted line is a declaration node with its
  names given, its value a node (hoisted function bodies become child nodes); the format interface returns nodes
  and formats name their hoisted lines through reference nodes; `declaredNames` goes. Liveness stays the text scan
  (`liveIn`), now reading names from the declaration.
- **5c1b:** every use of a hoisted name in `typefunctions` is a reference node (dependency lookups, pure fn aliases,
  regexes, unknown-key sets, class serializer slots, ctx fn calls, the circular guard), `EmitDependencyCall`'s leaf
  included; liveness is a walk over the tree; `liveIn` and the spelling check behind it go. Starts with C13's check
  (an oracle test comparing tree liveness with today's text liveness on every Go fixture, kept only while in
  review), which also lists any paste still hiding a reference.
- **5c1c:** the factory level to nodes: `WrapClosure`'s hoisted lines and body assembly, the cfn override redirect,
  the typed delegate, and the hoisted lines outside the walker registry (JSON composite, typed delegate, redirect,
  C29). The always-throw factory closes as "nothing to convert" (the runtime builds it, C29). 5c2 takes the
  signatures.

Phase B order (C20, C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a → 5b1b → 5b1c → 5b1d → 5b1e → 5b2 → 5a2 → 5c2 → 5e.
Waits for part 4 and 5a1. Must not run beside 5a1, 5c1b, 5c1c, any 5b1 piece, 5b2 or 5d (5d edits the `formats`
package: the format error keys and pure fn types part, C18), nor beside any part 3 still open (all edit the walker and
the emitters).

## Problem

Every line hoisted into a factory's prologue (`const re0 = new RegExp(…)`, `const val_X = utl.getRT('val_X')!`,
`const ctxFn0 = function(v){…}`, `let cs_x, cs_x_ep = -1`) is a string in the walker's ordered context items. Two
facts are then read back from text:

- **Which names a line declares:** `declaredNames` parses `const ` / `let `, splits on `,`, stops at ` `, `=`, `:`
  or the tsMark byte.
- **Which lines the body reaches:** `liveIn` keeps a line when its name is spelled in the body or in a kept line.

And a hoisted function's body is pasted in: the ctx fn hoist (`createFnInContext`) and validate's `propertyNames`
helper print the compiled child and glue its text into the declaration string, so a walk over nodes cannot reach
into hoisted code. Format checks are strings too (only the three structural formats got node forms in 3h), so
everything a format hoists or names is opaque text.

Phase B needs uses to be reference nodes (5c1b) and hoisted functions to be nodes with parameters (5b1a). Both need
a declaration to be a node first, and both need format checks to be nodes, or every format's regexes and pure fn
aliases stay invisible.

Tiny example, `string & {pattern: 'a+'}` validate, today:

```text
prologue item  "const reFmt0 = new RegExp(\"a+\", \"\")"      (string; names read back by declaredNames)
body           "return typeof v === 'string' && reFmt0.test(v)"  (format check pasted as text)
```

After this part: the item is a declaration node (keyword `const`, names `[reFmt0]`, value a text node); the format
check is a node whose `reFmt0` is a reference node pointing at that declaration. Printed text is the same.

## Context

### How hoisted lines work today (main at 8de3fb8; part 4 and 5a1 change nothing here but the bodies' form)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **The registry.** `Walker.ContextItems` is an `orderedItems`: a key list (insertion order, for deterministic
  output) and a key to string map. `EmitContext.SetContextItem(key, value)` adds a line, `HasContextItem(key)`
  dedupes it. `GetContextItem` has no caller (re-check: find references). The key is usually the declared name;
  the class serializer slot uses `csvar_<id>` for a line declaring two names.
- **About 27 registration sites** (re-check: find references of `SetContextItem` and of the registry's `set`):
  - helpers in `emitter.go`: the RT lookup (`registerRTLookup`), the pure fn alias (`UsePureFn`);
  - the ctx fn hoist (`createFnInContext` in `walker.go`), the circular guard skeleton (`cyP`);
  - regexes: validate (3), parse (2), validation errors, `kinds.go`, the parse union group, bigint wire;
  - unknown keys: the key list, sibling named-key set, sibling pattern regexes and predicate;
  - message constants: JSON union encode, JSON tuple decode; the tuple pop helper (prepare clone);
  - two-name `let` slots: class serializer, flat union layout;
  - validate's `propertyNames` helper (a function whose body pastes the compiled key check);
  - formats: `formats.HoistConst` (`formats/emit.go`) and the string pattern test (`formats/string/pattern.go`).
  Every value starts `const <name> = ` or `let <a>, <b> = `, so no nameless line exists (re-check on the
  merged main). `liveIn` keeps a nameless line always; that branch has no producer.
- **Speculative lines.** Some lines are registered before anyone knows a use will follow (the unknown-keys sibling
  set and pattern predicate, published by the parent for children that may not read them) or inside code that is
  later dropped (probes, inline attempts). `liveIn` is what drops them; that job stays until 5c1b.
- **Compile order** (`Walker.Compile`): compile the root, print the result tree into `Walker.Code` and drop the tree
  (part 2's lifetime rule), `Finalize`, the parse path pass (rewrites `Walker.Code` and every item string in place,
  adds params and call args to ctx fns; reads every item, kept or not, as binding sources), the circular guard
  (registers `cyP` and the find-cycle alias, prepends its text), and later `module.go` calls `ContextLines()`
  (`liveIn` over `Walker.Code`, joined with `;\n`) and hands it to `WrapClosure` as a string (C7).
- **The parse path pass adds only walker locals** (loop counters, for-in keys) as params and call args, never a
  hoisted name, so it cannot change which lines are reached. Re-check: the ids it adds come from the dynamic pieces
  of a path (`identifiersIn` on index expressions).
- **Hoisted function bodies.** The ctx fn hoist takes a body string: `wrapAsCtxFn` prints its child, trims it and
  passes the text; the prepare clone family passes printed children or builder text in five places; the parse
  union group passes its own text. Validate's `propertyNames` helper pastes `childRT.Src()` into its value. These
  are the pastes this part removes (C13). The trim in `wrapAsCtxFn` is 5b1a's (C11, C15).
- **Formats** (`typefunctions/formats`): `Emitter` has three string methods (validate check, validation errors
  check, transform), 42 implementations. Since 3h the structural formats (array, Set, Map) also have an optional
  node form and the node type lives in its own package that `formats` imports (O2). `formats.EmitContext` exposes
  `UsePureFn` (returns the alias string), `HasContextItem`, `SetContextItem`, `NextLocalVar`. About 35 format
  sites hoist or name a hoisted line: pure fn aliases (credit card, uuid, email, ip, domain, string format,
  date and time), regexes (pattern, string format, domain), the object format's key set, regex and three helper
  functions whose bodies name the set and regex. Readers of the methods: validate, validation errors, parse,
  format transform (one each), the error key scan (`formats/errorkeys.go`, unless 5d removed it), the resolver's
  mock site check (`compiler/resolver/mock_site_checks.go`, with its own recorder context) and about 75 calls in
  13 format test files. A nil context makes a format inline (IIFE, inline `new RegExp`): direct format tests only.
- **C19:** the structural formats' string methods are the format interface, not printing wrappers; this part owns
  the format interface returning nodes. 3h left the decision "whether the format interface returns nodes outright"
  to 5c (now 5c1a); it is decided here: yes.

### Decisions that bind this part

- Phase B rule: output byte for byte the same; part 1's comparison tool is the proof after the final rebase.
- C13: every build-time paste left on a path this part relies on becomes a listed child. Here: hoisted bodies.
- C11 / C15: the `wrapAsCtxFn` trim and ctx fn params are 5b1a's; this part keeps both as they are.
- C7 / C19: the factory level stays text here; 5c1c converts it.
- The umbrella's rule: no regex or text search to read generated code; `declaredNames` is one and goes.
- Repo rule "a removed thing leaves no trace": `declaredNames`, `GetContextItem`, the string forms of the format
  methods, the structural formats' optional node capability (folded into the methods) and the format context's
  `HasContextItem` / `SetContextItem` leave no alias, comment or test.

### Options rejected

- **Formats keep strings; the host captures what a format call hoisted or named and hangs those references on the
  format's node.** Small, but a second way to record a use (a record kept by the walker, which the umbrella
  rejected), imprecise if a format names one thing and uses another, and a text leaf cannot list children it does
  not print (the tree check forbids it). C19 settles it: formats return nodes.
- **A reference as a field on every node (the names its own text spells) instead of a node kind.** No extra node
  per use, but it grows every node (part 2's numbers: node count and bytes are the cost), and 5b1a needs a ctx fn
  call to be a node that points at its declaration. Rejected for a leaf node kind.
- **Switching liveness to the tree in this part.** Needs every `typefunctions` use to be a reference at once
  (about 100 sites); that is 5c1b's whole job. Here the references exist only in formats, so liveness stays the
  text scan, which reads the same text.
- **Keeping declaration nodes alive after `Compile` for `ContextLines()`.** Breaks part 2's lifetime rule (trees
  live inside one `Compile`); the walker keeps each declaration's final text instead.
- **Deriving names from the declaration's printed text.** That is `declaredNames` again.

## Blockers

- **The parse path pass rewrites hoisted text in place** (until 5b2). Solution: at the point the pass runs today,
  print every declaration once and run the pass over those prints exactly as today (all declarations as binding
  sources, kept or not); the walker then keeps each declaration's final text and its names, and drops the nodes.
  Lines registered later (the circular guard's two) are printed when `Compile` ends. Same text, same order.
- **The lifetime rule.** Declaration values are trees built during the walk. Solution: they are dropped with the
  result tree at the end of `Compile`; the lifetime test watches them (Tests).
- **The tree check only checks the result root.** A hoisted body pasted as text would pass. Solution: the compiled
  tree hook also checks each declaration's value as a root, so a hoisted body that prints a child it does not list
  fails (C13).
- **Format readers outside the families** (error key scan if 5d has not removed it, mock site check, format tests)
  want text. Solution: they print the node (`Src()`); the mock site recorder implements the new context methods.
  These are consumers of finished text (they evaluate or compare it), not decisions read from it.
- **The nil-context path in formats** (direct tests) inlines instead of hoisting. Solution: the hoist helper
  returns no node with no context, the caller builds the inline text node, as today.
- **Name order.** `NextLocalVar` calls stay where they are; only the value's form changes.
- **5d edits `formats` too** (C18). Solution: never beside it; whichever lands second rebases. If 5d's test calls
  the errors check by its string method, it prints the node.
- **Speed.** One declaration node per hoisted line (a handful per factory) and one reference leaf per format use:
  negligible next to part 2's numbers. No benchmark for this part; 5c1b measures the liveness switch.

No other blocker found. Checked: no marker API change (no paired `getRunTypeId` tests); the visitor rule is
untouched (no kind switch changes); disk caches store rendered text only, so no `FormatVersion` change; no scriptc
workaround moves (tsMark spans inside a value stay text pieces); no docs page describes hoisted lines.

## Design

### End state

- **Declaration node kind** (node package): a keyword (`const` or `let`), the names it declares (one, or two for the
  class serializer slots), and its value as a child node. It prints `<keyword> <names joined by ", "> = <value>`,
  exactly today's text. Built only through one constructor that takes the names; no other way to say what a line
  declares.
- **Reference node kind** (node package): a leaf pointing at a declaration and one of its names; prints that name.
  Formats use it now; 5c1b uses it everywhere else; 5b1a builds ctx fn calls on it.
- **The registry** holds declarations by key, in insertion order. Registering returns the declaration so the caller
  can build references to it; `has(key)` stays for dedupe and for "did the parent publish this set". No string
  values, no `GetContextItem`.
- **Hoisted functions** are declarations whose value lists the body as a child: the ctx fn hoist takes a node body
  (callers pass their child or their builder's node instead of a printed string; `wrapAsCtxFn`'s trim stays, done
  at print time on the listed child, until 5b1a), validate's `propertyNames` helper lists the compiled key check.
  Their `tsAnn` spans stay text pieces.
- **Formats return nodes.** Every format method returns a node ("no node" = today's `""`). The format context's
  `UsePureFn` and `HoistConst` return reference nodes to the declarations they register (no node with no context);
  `HasContextItem` and `SetContextItem` leave the format interface (the pattern test goes through `HoistConst`, same
  text). A declaration value may hold references (the object format's helper functions name its key set and regex).
  The structural formats' optional node form becomes the method itself. The four families glue the format node as
  a child; tests and the mock site check print it.
- **Liveness unchanged in kind:** `liveIn` reads names from the declarations (no `declaredNames`) and spellings from
  the final printed text, as today. `ContextLines()` reads the kept texts.
- **Compile** ends with no node alive: result tree, declaration values and format nodes are printed and dropped.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: registration sites, ctx fn hoist callers, format methods and readers, the
   pastes into hoisted bodies, whether 5d removed the error key scan. Fold differences into this todo.
2. **Node kinds** with unit tests (print shapes, reference points at its declaration).
3. **Registry of declarations:** every registration site builds a declaration with explicit names; `liveIn` reads
   those names; `declaredNames` and `GetContextItem` go; the parse path pass runs over printed declarations;
   `Compile` keeps final texts and drops nodes; the tree check and the lifetime test cover declaration values.
4. **Hoisted bodies as children:** the ctx fn hoist and the `propertyNames` helper list their bodies.
5. **Formats return nodes:** context returns references; every format method returns a node; families glue it;
   tests and the mock site check print it.
6. **Proof:** comparison tool after the final rebase, every emit mode and target; summary in the PR.

## Tests

- Node package (Go, new): a `const` and a two-name `let` declaration print today's exact text; a reference prints
  its name and points at its declaration; a declaration whose value holds a reference lists it.
- Walker (Go, rewritten): the "drops what the body never reaches" test builds declarations (lookup, helper that
  reads another lookup, two-name slot); the nameless-line row goes (no constructor builds one). The ctx fn hoist
  tests pass nodes.
- Tree check (Go): a declaration value that prints a child it does not list fails (seen failing on purpose); every
  package-test `Compile` checks declaration values.
- Lifetime (Go): the table gains a row with hoisted functions and format hoists; their values are unreachable after
  `Compile`.
- Formats (Go): existing format tests print the node, expectations unchanged; one new test per hoisting shape
  (regex, pure fn alias, object format helper naming its set) asserts the check's reference points at the
  registered declaration.
- Every `typefunctions`, `formats` and resolver Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`);
  the JS suites pass on a bootstrapped host (`pnpm test`).
- Comparison tool, full run after the final rebase: `SAME`, every emit mode and target, warm equal to cold.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and every user-facing behaviour stay the same, and no page or agent doc describes
hoisted lines or the format interface's return type.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle.

## Out of scope

- Uses of hoisted names outside formats as reference nodes, `EmitDependencyCall`'s leaf, liveness on the tree,
  `liveIn` and `spellsIdentifier` on the body, C13's oracle test: 5c1b.
- `WrapClosure`, the cfn override redirect, the typed delegate, the JSON composite's hoisted lines as nodes: 5c1c
  (the always-throw factory needs no change, C29).
- Factory and inner signatures, type module names as reference nodes, the `*RefsIn` scanners: 5c2.
- The `wrapAsCtxFn` trim, ctx fn params from accessor values: 5b1a to 5b1e. The parse path pass: 5b2.
- `tsMark` spans inside declaration values: phase C (7x, 8).

## Limits

- Liveness is still the text scan: a dead line whose name a user string or property spells is still kept (5c1b).
- Uses outside formats are still text until 5c1b, so a tree walk finds only format references.
- Parse-family declarations are patched as text by the parse path pass until 5b2.

## Done when

- Every hoisted line is a declaration node built with its names; `declaredNames` and `GetContextItem` are gone.
- Hoisted function bodies are listed children; the tree check covers declaration values and was seen failing on a
  pasted body.
- Every format method returns a node; the format context hands out reference nodes; `HasContextItem` /
  `SetContextItem` and the optional structural node form are gone from `formats`.
- No node outlives `Compile` (lifetime row passes).
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
