---
type: chore
spec: full-plan
size: complex
status: ready
created: 2026-12-25
---

# scriptc strict everywhere, part 1a: every type printer answers type nodes, the body types included

## Size

`complex`: one Go PR across the shared printer package, the convert package, the type functions package (the two
wire printers) and the code node package. It changes a shared abstraction: the answer every type printer gives, for
every kind, goes from text to a type node, and the printers learn the views a generated body needs. No output change:
type modules, `mion convert` output, api-types declarations and generated bodies stay byte-identical. Split out of
the former part 1 when the owner chose to widen the shared printer (2026-12-25): with the widening, the old part was
bigger than complex. Part 1b (the contract every typed place goes through, and the gap type node) builds on this one.
If the plan review finds this part too big, the seam is after stage 3 (every printer answers nodes, modules and
convert output identical) and before stage 4 (the body views).

## Problem

Generated code takes its types from two unrelated places. Module files (`T_`, `W_`, `C_`) are printed as text by
one printer per output, each one `PrintVisitor` switch over every kind. Body types (parameters, locals, casts) are type
nodes built by about 15 scattered helpers in the type functions package. Nothing ties the two: a kind can have a typed
module and an `any` body, or a body type that no module agrees with, and no single place answers "what type does this
kind have in this output".

The owner's umbrella rule for part 1: follow "the existing pattern in `ts-go-runtypes/AGENTS.md`: one printer per
output, one `PrintVisitor` switch over every kind (`typeprint.Printer`, like the wire type printers); emitters read
every type from it and never print `any` themselves". Today emitters cannot read their types from a printer: a
printer answers a string for a module file, and a body needs a node, narrowed by position.

Tiny example, an array of user objects, clone wire:

```ts
export type W_arr = W_user[];          // module text: the wire printer's array case, as text
function enc(v: T_arr): W_arr {
  const r0: W_arr[number][] = [];      // body type: a helper narrows the name by hand, no printer involved
  …
}
```

After this part the wire printer's array case answers a type node: printed, it is the module text above; asked for
the array's item view, it answers `W_arr[number]` as a node. Part 1b makes every body position ask it.

## Context

### Owner decisions this part implements (2026-12-25)

- **1a, widen the shared printer.** "WIDEN the shared printer interface (`typeprint.Printer`) so every printer,
  converters included, answers body types." Chosen over the recommended design (a separate body type visitor beside
  each module printer, with an agreement test), which is now a rejected option below.
- **1b, every typed place goes through the contract** (part 1b). This part gives the contract its per-output answers.
- **1c, the gap type node** (part 1b). This part gives refusals the reason the gap node will carry.
- Overall rule (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or a decision the owner listed
  explicitly).
- Tidy-up (owner, 2026-12-25): no scriptc part starts before the generated code optimisation, the visitor contract test
  and the generated mocks are fully merged. All three are on main now, so nothing blocks this part. The facts below were
  checked again on 2026-12-30 (main `ce9995ede`).

### Owner rules from the umbrella that bind this part (2026-12-15 unless marked)

- The goal is `scriptc build --strict --tier static-only` everywhere: the generator emits every type scriptc needs, no
  `any` / `unknown` in generated code. "Fix it with a general pattern, not issue by issue."
- Part 1 (umbrella line): "Every place a type enters generated code, by position, and the types each node kind
  provides for every family, read from one printer per output. Plan goes to the owner before building." Per kind the
  types for every family are value `T`, wire `W` / `C`, and any view an emitter needs (for example an object union read
  as one object with every member's field optional, a Map's entries).
- Typing changes annotations and casts only. This part changes no output at all.

### How type printing works today (checked on 2026-12-30, main `ce9995ede`)

- **The shared front door.** `typeprint.Print` resolves refs, asks the printer's `Reference` hook (a node printed as a
  name), guards cycles (`BackEdge`), asks `Format` (a format brand spelled instead of the kind), dispatches to the
  printer's `PrintVisitor` (one switch over every kind, no `default`), then wraps the text with `Meta` (user metadata
  intersection). Every hook and the visitor answer a string or an error. A refusal is an error carrying a message;
  the shared "not convertible yet" refusal names the kind and links the source conversion page. The walk carries the
  path (cycles), the module ids the text named (in first-use order), and, for a member printed through its container,
  the container and the member's index.
- **Who implements the interface: five printers and one test fake.**
  - Three in the convert package: the source printer (`mion convert` type target and the builders' escape text), the
    declaration printer (api-types declarations) and the data-only printer (`DataOnly<T>`, the `T_` modules generated
    code imports). The data-only printer is both a convert printer and the `T` output of generated code.
  - Two in the type functions package: the clone wire printer (`W_` modules) and the compact wire printer (`C_`).
    Both read their layout decisions from the encoder's own context (the keyed flat union layout, tuple slot roles,
    fixed tuples), so module and encoder agree by construction. A child prefix option names nested modules `W_` or
    `C_`, or the other form's prefix for the alias checks below.
  - A test fake in the printer package (`namingPrinter`) answers each kind's name, so the dispatch test sees every kind
    reach its own case.
- **Shared text helpers.** About 19 helpers in the printer package build the text the printers share: arrays, tuples
  and tuple members, unions (arms sorted by their printed text), object literals and their members, index signatures,
  `Record<string, V>`, class data, platform classes, type arguments, Map entries, Set items, literals, template
  literals, enum values, the readonly prefix, and the parenthesis a suffix needs.
- **What only the converters spell.** On top of the shared helpers the convert printers spell: method and call
  signature members, function types with their parameter names (a parameter default refuses), class modifiers,
  accessor tags and the `@nonEnumerable` JSDoc tag (on its own line, inside member text), format brand types
  (`TF.FormattedObject<…>` and the temporal brands), structural brands, user metadata as `base & {…}`, declared alias
  and class names, enum references, `unique symbol` names and platform class spellings. Their refusals become a convert
  diagnostic (`CodeUnsupportedKind` with the refusal's message).
- **Where module text is consumed.** The resolver's type module step prints every `T_`, `W_` and `C_` module, then
  decides aliases by **comparing printed text**: `W_x` aliases `T_x` when every reachable wire, printed with `T_`
  names, equals the value text; `C_x` aliases `W_x` the same way. Two extra printer instances exist only to print with
  the other form's names. The api-types generator and `mion convert` print through the declaration and source printers.
- **The type node model.** A body type is a code node type (a name of a module, a word, a number, a suffix `T[2]` /
  `T[number]` / `T[]`, a union, a tuple, parens, a function, a constructor, a predicate, a generic, an object): twelve
  kinds, immutable, shared freely, nil meaning "no type" so an untyped walk builds none. It lives in the code node
  package of the type functions package, which imports nothing from the type functions package. Its print records the
  modules a name needs imported. It has no intersection, no readonly operator, no readonly / accessor / tagged members,
  no method or call signature members.
- **The mock settings type is on nodes already.** `MockValuesPrinter` prints each `V_x` module from type nodes. It is
  not a `typeprint.Printer` and has nothing to convert; it only follows the node model when that moves. The mocks also
  added names to the model that move with it: a generic over an imported name (`MockAnswer<T_x>`), `MockCall`,
  `MockValues` and `MockMutable`.
- **Body types today.** About 15 helpers pick a body type (value type, wire type, wire type of a child, the typed target
  annotation, the readonly array fill form `T_x[number][]`, local binders, the signature rows, the copy type, …), and
  the mock emitters pick theirs the same way (list items, the readonly view `MockMutable<T_x>`, the settings type). They
  name modules and narrow them by position (`W_x[number]`); none asks a printer.
- **Row tests over the printers** (the visitor rule's coverage tests):
  - `TestPrinters_PrintOrRefuseEachKind` (convert): per kind, the declaration, data-only and source printers all print
    the kind's smallest node, or all refuse it with the "not convertible yet" diagnostic.
  - `TestWireTypePrinters_PrintsOrRefusesEachKind` (type functions): per kind, the exact clone and compact wire text,
    or the non-data wire, or "never reaches a printer".
  - `TestDispatch_EveryKindReachesThePrinter` (printer package): every kind reaches its own case of the fake; an
    unresolved ref or an out-of-range kind refuses.
  - Beside them: `TestPrintersCoverRunType` (every run type field has a printer disposition) and the front door tests
    (reference, back edge, format and metadata order; the member container and index).
- **The visitor rule** (`ts-go-runtypes/AGENTS.md`): one `...Visitor` function per walk over kinds, one switch, every
  kind, no `default`; "Another output → its own visitor"; a variant is an option field read inside a case; each node
  enters through its front door (`typeprint.Print` is one); a coverage test per walk; never an interface with one method
  per kind. The visitor contract test fails a kind switch without a label: `//mion:visitor <RowTest>`,
  `//mion:every-kind <RowTest>` (a helper about one node that lists every kind) or `//mion:kind-subset`.

## Blockers

- **The code moved under this plan.** The prerequisites landed: the five printer switches and the fake carry their
  labels and row tests, which this part keeps; a cast is one node carrying its form; arrow functions and the class
  handler module are nodes; the mock emitters came in as a new family. The interface, the printer list and the twelve
  type node kinds are as described above. Solution: stage 1 still re-reads the helper lists, which nobody pinned.
- **Text becomes nodes without moving a byte.** Every module file, every `mion convert` output and every api-types
  declaration must print exactly as today. Solution: each shared helper and each printer case builds the node that
  prints today's text; the node print is the only text producer. Proof: the existing golden and module tests unchanged,
  the output comparison tool with zero diff on the router runs, the convert and api-types fixtures unchanged.
- **The type node model lacks spellings the printers need.** Readonly arrays and tuples, readonly and quoted members,
  index signatures written `[key: K]: V`, intersections (metadata and brands), method and call signature members,
  accessor and class modifier tags, the JSDoc tag line, template literal types. Solution: the model grows the few kinds
  and member flags these need, each printing exactly today's text; template literal, literal and declared-name
  spellings stay words (atomic text the node does not walk into). Rejected: a word node holding a converter's whole
  printed member or type (glues printed text back into the tree, the same reason the body option of wrapping module
  text was rejected; a check walking the tree could not see inside it).
- **Where the type node model lives.** The printer package serves the convert package and api-types, and cannot depend
  on the generator. Solution: the type node model and its one print move down into the shared printer package; the code
  node package keeps using them, its module-import recording passed to the print as a hook. Rejected: the printer
  package importing the code node package (a shared printer used by `mion convert` would depend on a generator
  package); a second node model for the printers (two models drift, the very problem this part removes).
- **Union arm order is decided from printed text.** Arms sort by their printed text today. Solution: the union builder
  sorts its arm nodes by their print, computed once per arm; the print is a sort key, never parsed. Rejected: a new node
  order (moves bytes in every union module).
- **The alias checks read printed text back.** `W_x` aliases `T_x` (and `C_x` aliases `W_x`) when texts printed with
  swapped names match. Solution: compare the answers as nodes, a module name of the other form counting as equal, and
  drop the two extra printer instances. Same decisions, proven by the module tests and zero diff. Rejected: keeping the
  text compare (a decision taken on printed text, against the pipeline invariant that decisions are taken on nodes).
- **Views have no home in a printer.** A body needs more than a kind's type: the array item, a tuple slot, a member's
  wire pair. Solution: a view is a request the front door sets on the walk; the case of the kind it belongs to reads it
  (a variant is a field read inside a case, the visitor rule), through shared helpers where outputs agree; a view no case
  answered refuses at the front door with the reason "view outside this output". Rejected: a method per view (an
  interface method per question is the textbook visitor in another form); views in part 1b's contract only (the wire
  pairs and the merged record come from the wire layout only the wire printers read, so the contract would re-derive
  it, the drift this part removes).
- **"Inferred" is not a kind's answer.** Some body positions take no annotation on purpose (`let x = v.a`), some must
  have one (an empty `{}` or `[]` literal). That depends on the position, so it stays part 1b's contract answer;
  a printer answers a type node or a refusal. Supersedes the former design's "each body visitor answers a type,
  inferred, or a refusal" (owner decision 1a, 2026-12-25: the printers also serve the converters, where "inferred" means
  nothing).
- **Refusals need a reason, converters keep their message.** Solution: a refusal carries a reason from one closed list
  plus today's message; the convert diagnostic keeps reading the message, so convert output and diagnostics stay
  byte-identical. The printer reasons are kind groups and output facts: collapsed by the serializer (type parameter,
  intersection, enum member, rest, infer), no data form (methods and call signatures in data and wire), no wire form
  (function parameter), not convertible yet, anonymous cycle, view outside this output. Part 1b adds the gap reasons
  to the same list. In code a reason is named by its kind group or input family, or by a scriptc registry id, never by
  a part number (the repo rule: no file names a todo).
- **User-typed `any` / `unknown` is not a refusal.** A node of kind `any` / `unknown` is the user's type: every printer
  answers the word itself, with no reason, as today.
- **Render cost.** Module printing now builds nodes before printing. Atomic nodes are shared immutable values; a
  composite node allocates about what the text concatenation allocated. Solution: measure the render benchmark and the
  type module step before and after; the PR states allocs/op and time. No time limit on code generation (owner,
  2026-12-25: "No limit on the time it takes to generate code, we will do much more work so it is understandable it
  gets slower ... the time is just like a warning signal, any abnormal time should be investigated"). Render time is
  a warning signal only, never a stop rule: any abnormal rise is investigated and explained in the PR (what costs it,
  and why it is expected or what was fixed). Superseded (owner, 2026-12-25): the first plan's "a rise above 5% stops
  the PR and asks the owner".

None other found. Checked: no wire, cache format, marker API or public run-types type change; no JS package source
change; generated bodies untouched (no body asks a printer until part 1b).

## Design

### End state

1. **One answer per kind per output, as a node.** Every hook and every printer visitor answers a type node or a
   refusal. Module text, `mion convert` text and api-types text are that node's print; part 1b's contract hands the same
   node to generated bodies. So "one printer per output" holds for bodies too, with no second answer that could drift.
2. **Every printer, converters included.** The five printers and the fake answer nodes for every kind they print today;
   their switches stay the same switches (same kinds, same refusals, same labels). The converters build their nodes
   through the grown model; nothing they print becomes text glued into a node.
3. **Views.** A view is "the type at a part of this node" for one output, set on the walk by the front door and read
   inside the kind's case:
   - structural views every output shares, answered by the shared helpers, so a printer using a helper answers them with
     no code of its own, converters included: array item, tuple slot and rest items, property, index signature value,
     Map key / value / entry, Set member, union member. A view of a named node answers the name narrowed exactly as bodies
     write it today (`W_x[number]`, `W_x[2]`); a view of an unnamed node answers the part's own node;
   - output views only one printer owns: the wire printers' member pair `[i, X]`, object pair, merged record of an
     undiscriminated union (every member's field optional), sub-wrap pair `[0, A] | [1, B]` and fixed-tuples batch `null`
     slot; the data-only printer's readonly fill target (`T_x[number][]`), mutable view of a readonly node and a
     registered class's restored data `D_x`;
   - a view no case answered refuses at the front door with "view outside this output". The final view list is the one
     stage 1 re-reads from today's body helpers; part 1b adds none without a case answering it.
4. **Refusal reasons.** One closed list, the printer reasons above; part 1b extends it with the gap reasons. The convert
   printers' refusals keep their messages and diagnostics.
5. **The type node model in the printer package.** Grown by the spellings above, one print, the code node package's
   module-import recording as a hook. Each new kind or flag prints exactly today's text.
6. **Alias checks on nodes.** `W_` aliases `T_` and `C_` aliases `W_` from node comparison; the extra printers go.
7. **The rule, written.** The visitor rule in `ts-go-runtypes/AGENTS.md` gains one line: an output's printer answers
   type nodes; module text is their print and generated bodies read the same answers; a view is read inside its kind's
   case; never a second visitor beside a printer for body types.

### Stages

1. **Re-check and plan, then the owner.** On main: re-read the printer list, the shared helpers, the converter-only
   spellings, the type node kinds, the body helpers' views (every view a body narrows or spells today, the mock emitters
   included) and the row tests. Write the node model growth, the view list (per view: owning printer, case, named or
   structural answer) and the printer reason list into the plan. **The plan goes to the owner before any code**
   (umbrella rule). Their changes fold into this todo in the PR's first commit.
2. **The node model moves and grows.** The type node model and its print move into the printer package with the new
   kinds and flags; the code node package uses them. No printer changes; every test passes.
3. **Every printer answers nodes.** The shared helpers build nodes; the hooks and the five visitors and the fake answer
   nodes; refusals carry reasons; module, convert and api-types text come from the node print; the alias checks compare
   nodes. Output byte-identical everywhere.
4. **Views.** The front door takes a view; the shared helpers answer the structural views; the wire and data-only cases
   answer their output views; an unanswered view refuses with its reason. Nothing in a body calls them yet.
5. **Proof.** Go suite, JS suites (the convert and api-types tests included), the comparison tool with zero diff on the
   `ts` and `scriptc` router runs, the benchmarks. The rule line.

## Tests

- Go, `TestDispatch_EveryKindReachesThePrinter`: the fake answers a word node per kind; every kind reaches its case, a
  refused kind refuses with its reason, an unresolved ref and an out-of-range kind refuse. New rows: a view set on the
  walk reaches the case that answers it, is cleared after, and an unanswered view refuses with "view outside this
  output". Break one row on purpose, watch it fail.
- Go, `TestPrinters_PrintOrRefuseEachKind`: rows unchanged (the three convert printers print each kind, or all refuse
  it with the "not convertible yet" diagnostic, message unchanged). Added per kind: each printer's answer prints the
  expected text, and the structural views answer or refuse alike in the three printers, so a new view needs a decision
  in every printer, converters included.
- Go, `TestWireTypePrinters_PrintsOrRefusesEachKind`: rows unchanged for clone and compact text. Added per kind: the
  exact node print of each body view the wire printers answer (member pair, object pair, merged record, sub-wrap pair,
  batch `null` slot under fixed tuples, item and slot views), or the refusal reason.
- Go, the data-only printer's output views (readonly fill target, mutable view, restored `D_x`) pinned per kind in the
  convert row test's data-only column.
- Go, the alias checks: the module tests decide every `W_` = `T_` and `C_` = `W_` alias as today.
- Go, the node model: each new kind and flag prints today's text (one row each), including the JSDoc tag line and the
  quoted member key.
- Existing golden, module, convert, api-types and typed body tests unchanged; the comparison tool's diff is empty.
- No marker API change, so no `getRunTypeId` pair is needed.

## Docs

Website: none, because generated output, `mion convert` output and behaviour do not change. Contributor docs: the
visitor rule in `ts-go-runtypes/AGENTS.md` gains the printer line (End state 7); the printer package's own doc says
answers are nodes and views are read inside a case.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: every output is byte-identical, which the golden tests, the comparison tool and the same-behaviour check of
the optimisation feature already prove.

## Out of scope

- The contract every body position asks, the closed position list, "inferred", the gap reasons and the gap type node,
  the `any` / `unknown` sites and the source check: part 1b.
- Giving any kind a typed form: parts 3a to 3g. The views a later part needs beyond stage 1's list are added by that
  part, in the owning printer's case.

## Limits

- Users see no change: generated bodies still pick their types through today's helpers until part 1b, and every `any`
  / `unknown` is still there.

## Options rejected

- **A body type visitor beside each module printer, with an agreement test** (the former part 1's design): one body
  visitor per output (`T`, `W`, `C`) living next to that output's module printer, sharing its shape answers and atomic
  words, answering a type node, "inferred" or a refusal; an agreement test pinning that, for every kind both answer, the
  body visitor's node prints the module printer's text (atomic kinds) or the module name (module-worthy kinds). Its
  reasons: bodies need nodes and modules print text; the convert printers serve `mion convert` and api-types, where a
  body never needs their full text, so extending the shared interface to the converters looked too wide for one part.
  **Rejected: owner chose to widen the shared printer (2026-12-25).** Two answers per kind per output would stay, held
  together only by a test; the split into parts 1a and 1b answers the "too wide" concern.
- **"Extend `typeprint.Printer` to return type nodes for every output, convert printers included" as a rejected option**
  (the former part 1 rejected it as too wide, its agreement test keeping body and module answers equal). Superseded by
  owner decision 1a (2026-12-25): it is this part's design.
- **A second, body-only method on the shared interface** (each printer keeps its text visitor and adds a body visitor).
  Rejected: two switches and two answers per kind per printer again, the agreement test comes back, and the converters
  carry a switch no caller asks.
- **Converters keep answering text while the other printers answer nodes.** Rejected: two answer types behind one
  interface is not one interface, and the owner named the converters explicitly.
- **Converters refuse every view by hand.** Rejected: the structural views fall out of the shared helpers they already
  call; the front door refuses the rest with one reason, no converter code needed.
- **A method per kind on an interface (the textbook visitor).** Forbidden by the visitor rule. Rejected.

## Done when

- The owner approved the node model growth, the view list and the printer reason list before any code; the PR's first
  commit folds their changes into this todo.
- Every hook and every visitor of the five printers and the fake answers a type node or a refusal with a reason; no
  printer builds type text by hand; module, convert and api-types text are the node print.
- The views of stage 1's list are answered by their owning cases; an unanswered view refuses with its reason; the row
  tests pin every printer × kind × view answer and fail on a broken row.
- The alias checks compare nodes; the extra printers are gone.
- Output byte-identical: zero diff in the comparison tool on the `ts` and `scriptc` router runs; Go and JS suites pass
  with golden, convert and api-types fixtures unchanged; the PR states the benchmarks' allocs/op and time before and
  after, and explains any abnormal rise it investigated (no time limit, owner 2026-12-25).
- The visitor rule line and the printer package doc are written.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
