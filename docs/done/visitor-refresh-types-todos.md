---
type: docs
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-18
---

# Refresh the todos that name the old type printer shape

## Size

`small`: docs only, one concern (todos under `docs/todos/` describing the printers as they were), a handful of
lines in a few files, found by one search.

Final size: `small`, as planned: three todos, the six lines the search found, docs only.

## Intent

Part 6 of the visitor one-pattern feature (its umbrella lists this todo as follow-up F5) replaces the type
printers' interface: the 35-method `typeprint.Generator` (four hooks plus one method per kind, called through a
positional `arms` table) becomes `typeprint.Printer`, the four hooks plus one `PrintVisitor` method whose body is
one `switch` over every kind. The five printers are renamed from `...Gen` to `...Printer`
(`sourceTypePrinter`, `declTypePrinter`, `dataOnlyPrinter`, `CloneWireTypePrinter`, `CompactWireTypePrinter`), and
their tests follow (`TestWireTypeGens_*` → `TestWireTypePrinters_*`, ...).

Other todos still describe the old shape. A later session that reads them would design against an interface that
no longer exists, or copy the "one method per kind" pattern the repo now forbids. Update each one to the new shape,
so the next plan starts from the code as it is.

Part 6 has merged (#842): the names to write are the ones it shipped.

## Context

- Owner decision (2026-12-18), the reason for this todo: part 6 was planned on the printers as they were, without
  waiting for the type naming rework: "refactor those to the visitor switch pattern in their current state, no need
  to wait for any more types updates. we will reupdate any types todos after." This is that update.
- Root `AGENTS.md`, "A removed thing leaves NO trace": no spec line names a removed name. `docs/done/` is history
  and stays as written.
- At planning (2026-12-18, `origin/main` `32bc122`) the search below found: one line in the generated-code node
  tree feature umbrella, one in its type naming part (which also gained a Context line pointing at part 6's shape),
  and three lines in the scriptc typed generated code feature umbrella ("one printer per output, one method per kind
  (`typeprint.Generator`, ...)" and a test name). Re-run it: part 6 or later work may have changed the list.
- Re-run after part 6 merged (2026-12-18, `origin/main`): the same five lines, plus a third line in the type
  naming part (the Context line part 6 added). The first regex missed `TestWireTypeGens_` (`_` is a word character):
  `TypeGens?(\b|_)` catches it.
- No prior discussion beyond the owner's words above.

## Direction

- Find every hit, excluding `docs/done/`:

  ```sh
  rg -n "typeprint\.Generator|Generator interface|one method per kind|\barms\b|refuseKind|TypeGens?(\b|_)|TypeGen_|CloneWireTypeGen|CompactWireTypeGen|sourceTypeGen|declGen|dataOnlyGen|outputGen|namingGen|TestGenerators|dataonlygen|declgen|sourcegen|generators(_test)?\.go" docs/todos
  ```

  Read each hit in context: `arms` also means union arms, which stay.
- Rewrite each to the shipped names: the printer is a `typeprint.Printer` whose `PrintVisitor` is one switch over
  every kind; renamed types and tests by their new names. Where a todo asks to "follow the existing pattern" of one
  method per kind, it now follows the visitor rule in `ts-go-runtypes/AGENTS.md`.
- Change only what describes the printers. A todo whose plan depended on the old shape (for example the type naming
  part's hooks) gets one line saying its plan must be re-checked against `Printer` + `PrintVisitor`, not a replan.
- The implementer plans the details.

## Docs

The todos themselves are the change; no website page, agent doc or CHANGELOG entry.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The search above, run over `docs/todos/`, finds no old printer name; every remaining `arms` hit means union or switch
  arms, not the printers' table.
- Each touched todo names the printers as part 6 shipped them.
- F5's line in the visitor one-pattern umbrella (moved to `docs/done/` by part 6) is ticked `done (#PR)`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file
  (none expected), each committed on its own.

## Plan: refresh the three todos (approved 2026-12-18, orchestrator brief)

- `feature-generated-code-ast/part-8-type-module-names.md`: its two Context lines on the printer shape become one
  line saying the printers are `typeprint.Printer`s and the plan must be re-checked against `Printer` +
  `PrintVisitor`.
- `feature-generated-code-ast/feature.md`: the visitor overlap line names `typeprint.Printer` (one `PrintVisitor`
  switch each) and asks to re-check the plan against it.
- `feature-scriptc-typed-generated-code/feature.md`: "one method per kind (`typeprint.Generator`)" becomes "one
  `PrintVisitor` switch over every kind (`typeprint.Printer`)"; the coverage test example becomes
  `TestWireTypePrinters_PrintsOrRefusesEachKind`.
- The search regex gains `TypeGens?(\b|_)`, so test names like `TestWireTypeGens_` are found, and the renamed
  file names (`dataonlygen`, `declgen`, `sourcegen`, `generators.go`), found in review.
- The type naming part calls the data-only and wire printers "printers", not "generators", and names
  `convert/dataonlyprinter.go`. The scriptc umbrella's `{}` evidence points at `dataonlyprinter.go` +
  `typeprint.ObjectText`, with a re-check line on where the typed form goes.
