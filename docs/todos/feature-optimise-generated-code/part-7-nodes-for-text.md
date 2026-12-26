---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 7: nodes in place of what is left as text

## Size

`complex`: one PR across the code node package, the type function emitters and the format packages. It adds two forms
to the function construct (arrow and method) and one print that gives a factory and its body. All Go, no JS package source changes.
At the top of `complex`: six small pieces on one model (the tree is the only record); a split would put the same
construct change in two PRs.

Final size: as estimated. What differed from the plan: the print hands out the body's text, not a byte span; the format
tests share one context package (`formatstest`); the `h/` module allocates more, not less (see Blockers).

## Todo check

Checked against `main` at 248b8ed, after parts 3 (#917), 4 (#918), 5 (#922), 3b (#923) and 6 (#925).

- **Arrows left:** the override redirect, the sibling patterns predicate, six unique key callbacks (two with a
  `[key, value]` pattern) and the `h/` rebuild default. Two more exist only without a context, `HoistCall` and the array
  `canon` fallback, and go with the nil branches. Part 4 took every other arrow of the inventory below.
- **Print:** constructs print compact, and the printer drops a final `;` before a `}` (part 3b). So a body's span
  equals its own print only because no factory body ends with `;`: a test holds it.
- **Redirect and factory header:** the factory names no parameter type and the redirect prints `return(v)=>f(v)`
  (part 6). The examples below show the older form.
- **Nil context branches:** six (`EmitsTypes`, `Hoist`, `HoistCall`, array, object, bigint). The date one is gone.
- **Equality cases:** the run-types `uniqueItems` kinds test already holds every case the `canon` test had
  but one, two equal Dates, which moves there.
- **Encoders:** each family keeps its own "copies as is" question and the moment it asks it.
- **Epoch slot:** the 4 bytes per class serializer slot are accepted.

## Problem

The generated code is a tree of code nodes, but some things are still glued from text, or built and printed twice, so
no walk over the tree sees what they hold:

- **Arrow functions.** `(k?: any) => re0.test(k)`, `v.map((uk0: T_x) => …)`, the override redirect
  `((v: any, pth?: any, er?: any): any => f(v, pth, er))`. Each is pieces of text around an annotation node. The
  function construct has no arrow form, so their parameters are not parameters: the `_` of an unread one is decided by
  hand at each site (or not at all), and a walk that asks "who reads this local" cannot see them.
- **The errors families' path and list.** validationErrors and unknownKeyErrors take `pth` (the path so far) and `er`
  (the errors list). Both are parameter leaves of the inner function, yet about 20 places still write them as text
  (`pth.push(`, `er.length`, `return er`), and the format packages take the list as a string through about 120 lines
  in 22 files. So the `_` decision cannot ask whether they are read: it assumes they are (`markUnread` passes them as
  "assumed read"), and the tree check has an exception list for exactly these two names.
- **The `h/<id>` class handler module.** A TypeScript-only module, written for target scriptc, with one register
  function and one handler object per registered class. Its code lines are a text template; each type in it is printed
  on its own (about ten separate prints) and its run-types type names are recorded by hand in a list beside the text.
- **A hoisted line with two names.** The class serializer slot is `let cs_x, cs_x_ep = -1`: one declaration holding two
  names, so the declaration node carries a second reference that every walk and the printer must know about.
- **Two locals written as text.** `okVar` (the errors families) and `cyR` (their circular check, parse and the JSON
  composite) are declared and read in text, so nothing can ask whether a function reads them.
- **Two near-equal Map and Set encoders.** The plain clone (prepareForJson) and the compact encoder (compactForJson)
  each have their own function for a Map or a Set. Both end in the same copy loop; they differ only in how they learn
  that the entries copy as they are.
- **Emit mode `both` prints a function's body twice**: once for the `code` string and once inside its factory. Both
  hold the same JS.
- **A text helper only tests reach.** The array format's unique items check has a fixed JS text fallback (`canon`,
  `nonData`) used only when no emit context is given, which only direct emitter tests do. Production never prints it.

Tiny example, the sibling patterns check today: `const ppSkip_x = (k?: any) => re0.test(k)` is text, an
annotation node, text, a reference, text, an accessor. After: one function construct in arrow form with one parameter
`k` and the expression body `re0.test(k)`. Same print.

## Context

### How it works today

- A **code node** (`codenode.Node`) is text pieces and child nodes. Kinds: text, glue, declaration (a hoisted line),
  reference (a use of a declared name), accessor (a value of the walked input, like `v.a[i0]`), path (an error path),
  type name, and the TypeScript-only constructs: annotation, cast, `!`, unread `_`, type arguments, function.
- The **function construct** prints `function Name(params): Result{body}`, with `return ` before an expression body.
  A parameter is an accessor leaf plus a type, a default and an `Unread` flag (a TypeScript-only `_`).
  Walks visit a function's parameters and body: who reads a local (`ReadsLocal`), which hoisted lines are reached
  (`Reached`). A path leaf holds the locals it reads.
- A **declaration** prints `const name = value`, or `let name, second = value` when built as a pair (`LetPair`). The
  pair has one caller: the class serializer's slot and the epoch it was read at.
- The tree is printed as JS and as TypeScript. `PrintAs` measures, then prints into one allocation, and gives the type
  names the TypeScript print wrote, so a module's imports come from the print, not from a list kept beside it.
- **The factory slots** of an entry: in emit mode `code` the body as a JS string; `functions` the factory as JS;
  `both` both of those; `ts` the body as a JS string plus the factory as TypeScript. In `both` the body is printed on
  its own, then again inside the factory print.
- **`_` on unread parameters.** `codenode.Function` gives a parameter nothing in the body reads a TypeScript-only `_`
  (`noUnusedParameters`) when the function is built. The walker passes the
  errors families' `pth` and `er` as read (`CountsRead`). Since the move to nodes no parser decides `_`; the tree check
  parses every typed factory and fails when a parameter's `_` disagrees with its reads.
- **The tree check** (Go tests only) also fails when a node's own text spells a local or an argument
  (`checkSpelledLocals`), except `pth` and `er`, listed as text arguments.
- **The format packages** take a context interface. A few helpers accept a nil context and then build code another
  way (the unique items fallback above, the `any` annotation helpers, `Hoist`, `HoistCall`, the two-bounds locals of
  the date and object errors checks, a bigint check); production always passes a context, only direct emitter tests pass nil.
- **The `h/` module** is rendered by the resolver beside the type modules (`t/`, `w/`), for target scriptc only, one per
  registered class. The registration call in user code is rewritten to call its `__rtcsReg_<id>` function, so the
  handler lands in typed slots scriptc can call statically. Its shape per registration: serialize slot (only with a
  serialize), deserialize slot, the register function `(cls, handler, id)`, then the `__rtcs_<id>` object with `ser`
  and `des` methods; with no deserialize and a class `new cls()` can rebuild, an arrow default rebuilds the instance.

### Decisions and constraints

- Output may change in this phase; the tests are the safety net, `pnpm miondevx core output-compare` shows what moved
  and the PR explains it. Heavy pre-publish e2e lane on this PR (label `pre-publish-e2e` at open time).
- Nothing reads printed code back to decide anything (code-style rule). The one exception kept: a test-only parse of a
  print in the tree check. A print may report where a node it printed starts and ends: that is a fact of the print,
  not a read of code.
- A removed thing leaves no trace: no alias for a removed helper or field, no note naming it.
- scriptc compiles the typed output: any type change runs the scriptc suites, no pinned count raised.
- Which file a function or a type lands in does not change; how a pure function's id is made does not change.
- Part 4 hoists the per-call arrows of the string and date formats and of the unique items checks into hoisted
  functions whose parameters are nodes. This part does not touch those sites again; it takes every arrow left.

### Facts found, with how to re-check them

- **Arrow sites on main** (search the emitters for ` => ` in built code): the sibling patterns predicate (unknown keys
  shared code), the override redirect, validate's contains and patternProperties closures, email and domain checks,
  the JSON content check, the inline object walk, the datetime split position (two sites), the unique items copy of a
  Set and of a Map, six unique key callbacks (`.map(`, `Array.from(…, cb)`, two with a `[key, value]` pattern), and
  the `h/` module's rebuild default. About 20. Part 4 takes the per-call ones; expected left for this part: the
  redirect, the sibling patterns predicate, the unique key callbacks part 4 keeps inline, the `h/` rebuild default.
- **Errors arguments:** `ArgName("pλth")` / `ArgName("εrr")` are the only reads of `ArgSpec.Key`, about 13 calls;
  literal `"er"` in 4 more; the format packages pass `errorsArr string` from `EmitValidationErrorsCheck` down to
  `FormatErrCallWith`, which writes `errorsArr + ".push({…"`. The path is already a node at most sites
  (`pathArgument()`), but push/pop (`popPath`), `pth.slice()`, `pth.concat(`, the circular guard and `callRTErr`
  write it as text. Measured when the parser that decided `_` was removed: none of 44,958 factories has an unread
  `pth` or `er`, so taking the assumption away changes no byte. Re-check: the tree check's bindings check and
  output-compare's `_` check (`wrongUnderscores`) both ask the same question of every typed print.
- **The `h/` module cost**, measured on main with `testing.AllocsPerRun` over the five rows of the class handler
  module test: 67 to 105 allocations and 540 to 1155 bytes of text per class (the umbrella said 81). One `h/` module
  per registered class, under target scriptc only, so the time is a few microseconds per class per build.
  Re-check: a throwaway test calling the module builder in `AllocsPerRun`.
- **A named handler type costs bytes.** `let ser_x: ((v: T_x) => W_x) | undefined` and the register function's
  `handler: {serialize: (v: T_x) => W_x; …}` spell each handler type twice. A `type S_x = (v: T_x) => W_x;` line
  plus two uses is always longer: by 3 bytes plus the id length per type. The module is TypeScript only and compiled
  by scriptc, never shipped as JS.
- **`handler?.deserialize`.** Written in two branches. It needs the `?` only when the handler parameter is optional,
  which is the case only with neither serialize nor deserialize. In the "serialize, no deserialize, cannot rebuild"
  shape the handler is required and the `?` is dead (seen in the class handler test's "optional serialize" row).
- **`_id?: FnTypeEntry | string`.** The id is the call's third argument (the injected `classSerializerReg` entry, or a
  string the user passes), so the parameter must stay; nothing reads it. Its type is the module's only reason to
  import `FnTypeEntry` from `@mionjs/run-types/runtime`: about 70 bytes per module, and one import.
- **The epoch slot pair.** One caller (the class serializer lookup), which reads and writes both names. Two lines,
  `let cs_x` and `let cs_x_ep = -1`, cost 4 bytes more per class serializer slot than the pair (`;\nlet ` in place of
  `, `), 3 once part 3 drops the newline. In exchange the declaration loses its second name, `LetPair` and `Second`.
- **The Map and Set encoders** already share the copy loop (`iterableCopy`). The clone asks first whether every
  inner type is JSON compatible and extra proof, and copies as is without building the children; the compact one
  builds the children, then copies as is when each is the identity of its entry. About 25 near-equal lines.
- **Emit mode `both`:** the second print allocates nothing more and costs about 3% of the render time in that mode
  (share of the print step in a profile: 10.8% before, 13.4% with the second print). Mode `ts` cannot share: its body
  string is JS, its factory TypeScript. Re-check: profile a render in mode `both` with and without the second print.
- **The unique items text fallback** is reached by two array format tests: one checks the text holds `canon`, one runs
  it under node against a list of equality cases (`0` and `-0`, key order, `undefined` keys, functions, regexps,
  symbols). The pure fn the production path calls holds the same rule.
- **The pure fn typed text and the module renderer keep their name list.** The pure fn typed text is the author's own
  code copied with its types by the TS-AST copier; its run-types names are written beside the text into the published
  `mion-pure-fns/` index (`runTypesNames`), so a list is stored on disk whatever builds the text. The entry module
  renderer joins many entries whose code was printed earlier and arrives as text plus its names: it needs a set of
  names across entries in any form. So `codenode.NameList` stays for those two; only the `h/` module drops it.

## Blockers

- **Parameters spelled as text in a body.** A construct parameter is an argument leaf, so a body that spells it in
  fixed text (`e.lastIndexOf('@')`) reads it without `ReadsLocal` knowing, and the construct would write `_e` on a read
  parameter. Solution: each spelling is the parameter's leaf; the tree check's spelled-locals rule fails on any one
  left. The format arrows (email, domain, datetime, about 15 spellings) are part 4's sites, so part 4 does this for
  them when it hoists them; this part holds every arrow it converts to the same rule. Rejected: marking parameters
  read by hand, the exact shortcut this part removes for `pth` and `er`.
- **A `[key, value]` parameter.** Two unique key callbacks destructure a Map entry, `([uk0, uv0]: [K, V]) => …`.
  A parameter is one accessor today. Solution: a parameter may be an array pattern, a list of accessor leaves printed
  `[a,b]`, with the type after it; walks visit each leaf. Its leaves get no `_` (the bindings check skips patterns,
  and today's bare elements pass every typed check). Rejected: `(e) => e[0] …`, more bytes and a new read per use;
  keeping the pattern as glued text, which is what this part removes. If part 4 hoisted both callbacks, the pattern is
  part 4's and this part only shares the parameter form.
- **An arrow's expression body that is an object literal** would print `=> {…}`, a block. No site has one. Solution:
  the construct's comment says an object body takes a block body; nothing reads the print to check it.
- **The end fact.** Checked, no blocker: a block-bodied arrow ends with `}` (end fact brace, as the function construct
  today); an expression body ends as its body ends. The tree check holds the fact to the print. An inline arrow is
  never the end of a statement, and hoisted lines are joined with `;`.
- **Where `_` is decided.** `codenode.Function` decides it from the body it is given; the arrow and method forms go
  through the same step. This part only removes `CountsRead`.
- **The `noop` body `return er`.** The validationErrors finalizer returns text `return er`. `Finalize` gets the
  walked value, not the list. Solution: the walker hands it the accessor it returns, so the noop body is built from the
  list's leaf.
- **A `let` with no value.** The slot `let cs_x` has no initial value, and a declaration always has one, which every
  walk visits. Solution: a declaration may be a `let` and may have no value; walks over a declaration skip a missing
  value (the path pass, `Reached`, `ReadsLocal`, the lifetime and tree checks). Its type stays on the slot name (`any`
  today, part 6 may set a better one); the epoch's `-1` gives TypeScript its number. Rejected: `let cs_x = undefined`,
  more bytes for the same meaning.
- **One encoder, two questions.** The clone's question is asked before the children are built (they need not be), the
  compact one's after (it needs them). Solution: one encoder for Map and Set takes the family's "copies as is"
  question as a step: either a test on the inner types before building, or a test on the built children after. The
  JSON-compatible pre-check stays the clone's, so the clone builds no more than today. Rejected: asking the identity
  question in the clone too, which builds every child the pre-check skips.
- **One print serving two slots.** The `code` slot is the body alone; the factory print holds the body inside. Solution:
  `PrintWithBody` prints a function and gives its text and its body's text, the part of the same print between the
  braces; in mode `both` the factory is printed once and the `code` slot is that body, quoted. The printer drops a final
  `;` before a `}`, and no factory body ends in one, so the body prints as it does alone (the tree check holds it). Rejected: keeping the first print, which is the text a node keeps and the model forbids; reading the
  body back out of the factory text by a search, which reads code.
- **Format helpers with no context.** Making the context required changes the format interface's contract and the
  direct emitter tests. Solution: every format helper takes a context, production already passes one; the tests use
  the stub context the structural tests already have (one shared stub for all format test packages). The unique items
  text fallback and its two tests go; the equality cases move to the run-types tests of the unique items pure fn
  where a case is missing there. The other nil branches (the `any` annotation helpers, `Hoist`, `HoistCall`,
  the two-bounds locals, the bigint check) go with it, as the same shortcut.
- **`_id?: unknown` under scriptc.** scriptc must accept an unread `unknown` parameter that receives an entry object or
  a string. The scriptc strict class suites run registrations. Solution: take it, the scriptc suites decide; if scriptc
  refuses, keep the current type, name the scriptc refusal in the PR and delete the umbrella entry with that reason.
- **The `h/` module has methods and an arrow.** `ser(v: T_x): W_x {…}` is a method, which the function construct
  cannot print (it always writes `function`). Solution: a method form (below). Rejected: `ser: function(…)`, more
  bytes and a change to the handler object's shape for no gain.
- **Allocation budget of the `h/` module.** Nodes allocate too. Solution: one tree, one print (today about ten); the PR
  measures allocations and time before and after on the five registration shapes. A rise goes to the owner before
  merge, no fixed threshold. Measured: 6 to 14 allocations more per class (65 to 102 before, 72 to 114 after) and about
  0.2 to 2.3 microseconds, for 19 to 25 bytes less text plus one import line; the owner decides in the PR. Rejected: building the types "once per handler shape" (the umbrella's idea): every type
  names the class id, so nothing is shared between classes; within one module each type is already built once.

None other found. The disk cache format goes to v48: the stored JS changes by the class slot lines and by some local
numbers in the compact encoder (the `h/` module is rendered fresh). No marker API change; no JS package source change
beyond test cases. The import path contract counts one print in the `h/` builder, as before; its count for the factory
slots goes from 3 to 4 call sites, one per emit mode, while a render in mode `both` prints once instead of twice.

## Design

### End state

- **The function construct has three forms**: function keyword (today's), arrow, method. One construct, one printer
  arm, one set of walks. The form decides only the head and the arrow: `function Name(params): R{body}`,
  `(params): R => body` or `(params): R => {body}`, `Name(params): R{body}`. Parameters are joined with `,` in every
  form (the function form's spelling today).
- **A parameter is an accessor leaf or an array pattern of leaves.** Every walk over a function (`anyChild`, so
  `Children`, `Reached`, `ReadsLocal`, the path pass, the tree check) sees the pattern's leaves.
- **Every arrow in a factory is the construct.** Its parameters are argument leaves; its body spells them only through
  those leaves. The construct decides their `_` when built, as it does for every function. The hand-made `_` of the unique key callbacks goes (`ctx.declared` stays for loop heads).
- **`pth` and `er` are values everywhere.** The emitters reach them as the walker's argument leaves (the path one
  exists, a twin for the list is added), push/pop, slice, concat, the circular guard, the noop return and the errors
  call are built from them. The format interface takes the list as a node, not a string, and `FormatErrCall` glues it.
  `ArgName` and `ArgSpec.Key` go (they had no other reader). `CountsRead` goes; the tree
  check loses its text-arguments exception.
- **A declaration holds one name.** `const` or `let`, a value or (for `let`) none. The epoch slot is two lines; the
  pair, its second reference and `LetPair` go.
- **One Map and Set encoder** for the clone and the compact families, with the family's "copies as is" step.
- **Emit mode `both` prints each factory once.** The `code` slot is the body's part of that print.
- **The format packages always get a context.** No nil branch, no text fallback; tests share one stub context.
- **The `h/` module is one node tree printed once as TypeScript.** Its slots are annotated lets, its register
  function and its `ser` / `des` methods are function constructs (function and method forms), its rebuild default is
  an arrow, its data reads are accessor leaves (`data.x`, `instance['a-b']`). `PrintAs` gives its text and its names;
  the hand list and the per-type print helper go. Its output changes: `handler?.` only where the handler is optional,
  `_id?: unknown` (so no run-types import), and the construct's spelling (`): void{`, parameters joined by `,`).
  The line layout (one statement per line, two-space indent) is kept: the module is read when a scriptc build fails.

### Stages, each leaving the tree working

1. **Spec check.** Re-take the arrow inventory after part 4 and part 6 (which arrows part 4 hoisted, which parameter
   types part 6 set). Re-count the text spellings of `pth` and `er` and the nil-context branches. Fold differences in,
   name them in the PR.
2. **Construct forms.** Arrow and method forms, array pattern parameters, end facts; a `let` declaration with or
   without a value; one print for a function and its body. Codenode tests.
3. **Arrows.** Move every remaining arrow to the construct: the redirect, the sibling patterns predicate, then the
   unique key callbacks part 4 left inline.
4. **Errors arguments.** The list leaf beside the path leaf; every text site built from them; the format interface
   takes a node; `ArgName`, `ArgSpec.Key`, `CountsRead` and the tree check exception go.
5. **Small model cuts.** The epoch slot as two lines and the pair gone; one Map and Set encoder; mode `both` from one
   print; the format context required, the text fallback and the other nil branches gone, tests on the stub. `okVar` and
   `cyR` as value leaves.
6. **`h/` module.** One tree, one print, the three output changes above; the resolver keeps taking text and names
   from the builder as today.
7. **Proof.** Go suite, JS suites, scriptc suites (full and `--fixed-tuples`), output-compare full run after the final
   rebase, pre-publish e2e lane.

## Tests

- Go, codenode: each form prints as expected in JS and TypeScript (expression and block arrow bodies, typed and
  untyped parameters, an optional parameter, an unread one with its `_`, an array pattern with its type, a method);
  the end fact of each; the `_` of an arrow; `ReadsLocal` sees a read inside an arrow and inside a pattern; a
  `let` with no value prints `let name: T` and every walk passes it; the body a factory's print gives equals its
  own print.
- Go, tree check: the text-arguments exception is deleted, so a text spelling of `pth` or `er` fails the check; break
  one site on purpose and see it fail once. Arrow parameters fall under the spelled-locals rule and the bindings check
  (typed, `_` exactly when unread).
- Go, factory slots: in mode `both` the `code` slot equals the body printed alone, for every factory the Go suite
  renders (a test hook comparing the two, then the second print is gone from production).
- Go, encoders: the existing Map and Set clone and compact tests pass unchanged; the clone compiles no child when its
  pre-check answers (a test emitter records the types it compiles).
- Go, formats: the tests that pass `"er"` pass the list leaf; tests that passed no context pass the shared one; error key
  tests unchanged (`TestErrorKeys_MatchPushes`). The unique items equality cases run in the run-types JS tests of its
  pure fn.
- Go, class handler module: each registration row's expected text updated for the three output changes; its names
  are the ones the print reports (no `FnTypeEntry`); new: the module's print passes the bindings check (every
  parameter typed, `_` exactly when unread) for every row.
- Existing tests whose expected strings change only by spelling: the class serializer slot, named in the PR.
- Go suite: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`. JS: `pnpm test` on a bootstrapped host.
- scriptc suites, full and `--fixed-tuples`, no skip count or pin raised (the `h/` module's types and the slot lines
  change).
- `pnpm miondevx core output-compare`, full run after the final rebase: the diff is the class serializer slots (two
  lines), the `h/` modules (scriptc target) and the local numbers of one nested Map in the compact encoder; mode `both`
  has no other change. The PR shows size and render time before and after
  (mode `both` included), and the `h/` allocations on the five shapes.

## Docs

None, because no page shows a generated arrow, the errors arguments, the serializer slot or the `h/` module.

## Fuzzing

None new: the output barely moves, and the generated-code oracle and the scriptc suites already cover these shapes.

## Out of scope

- Arrows that are not factory code: the entry module renderer's `c` lookup arrow (module text, no tree) and the source
  rewrite's `(() => {}) as any` replacement. Nobody: neither is part of a factory tree.
- Hoisting per-call arrows, and the parameter spellings inside them: part 4. Types of arrow parameters, of the epoch
  slot and of the `h/` handler slots: part 6.
- The pure fn module's two type spellings: part 6.
- The pure fn typed text and the entry module renderer as nodes: dropped from the umbrella with the reason above.

## Limits

- `codenode.NameList` stays for the pure fn typed text and the entry module renderer; their names are stored or joined
  across entries, so a tree could not be the only record.
- Array pattern elements never get a `_`; an unread element stays bare, as today.
- Emit mode `ts` still prints the body twice, once as JS and once inside the TypeScript factory: the two texts differ.

## Done when

- No factory code glues an arrow from text; every arrow is the function construct.
- No emitter writes `pth` or `er` as text; `ArgName`, `ArgSpec.Key`, `CountsRead` and the tree check's
  text-arguments exception are gone.
- No declaration holds two names; `LetPair` and the second reference are gone.
- One Map and Set encoder serves the clone and compact families.
- Mode `both` prints each factory once, with the same output as before.
- No format helper accepts a nil context; the unique items text fallback is gone.
- The `h/` module is one tree printed once; it keeps no name list; `handler?.` only on an optional handler; `_id` typed
  `unknown` (or the scriptc refusal named and the entry deleted).
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised; the pre-publish e2e lane passes.
- The PR shows size and speed before and after and explains the output diff.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
