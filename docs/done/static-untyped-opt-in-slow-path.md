---
type: feature
spec: guidelines
status: done
created: 2026-12-03
---

# Static builds: opt in to a slow untyped path instead of a hard error

**Needs first:** the thrown errors work that sends a catch-all `errorData` through scriptc's untyped encode (it
builds the slow-path mechanism this reuses).

## Intent

A static build refuses every `any` / `unknown` with a hard error (`static-data-untyped` and its siblings, all
`LevelError` in `ts-go-runtypes/pkg/diagnostics/codes_static.go`). Some of those types could still work natively:
scriptc runs untyped values on its dynamic path, slower but correct. A user who accepts the slower path for one
type, or a whole project in adoption, should be able to say so and keep building, instead of rewriting the type.

The strict default stays: no opt-in, no untyped code in a static build.

## Direction

- Reuse the existing directives, no new syntax:
  - per site: `@mion-downgrade-error` (keeps printing, stops the halt) or `@mion-expect-error` (removes the
    finding), both in `ts-go-runtypes/pkg/diagnostics/expecterror.go`;
  - project-wide: the `downgradeErrors` option (`downgrade.go`).
- Today a `LevelError` can never be downgraded ("no output to carry on with"). For each static code, decide whether a
  working slow path exists. Those that have one move to `LevelRuntimeError` and, when downgraded, emit code that uses
  scriptc's untyped path for that type only. Codes with no working output (a refused feature, a wrapper slot,
  reflection) stay `LevelError`.
- The slow path stays local: only the downgraded type's functions go untyped; every other type keeps the fast path.
  Note under scriptc that one untyped member sends the whole parsed document down the slow route, so a downgraded
  member slows the whole body it is part of: say so in the diagnostic and the docs.
- The implementer plans the details: which codes qualify, how the emitter switches per type, and the tests proving
  the fast path is untouched for every other type.

## Docs

The diagnostics catalog entries of the codes that become downgradable (generated), and the static build section of
the run-types docs, existing section on what a static build refuses: how to opt in, and the cost.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A downgraded untyped type builds and runs natively (scriptc opt-in test), same output as Node.
- Without the opt-in, the build still fails as today.
- A test proves types not downgraded keep fully typed, fast-path code.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: untyped slow path (approved 2026-12-04)

Measured before planning (`mion compile --emit-mode static`, a type with `meta?: unknown; extra: any`): the encoder,
validator and validation errors functions are already written for an untyped member (they pass it through). Only the
JSON decoder is refused: its parse target `WP_<id>` has no spelling for an untyped member, so the decoder is a
`throw` stub.

1. Only `static-data-untyped` has a working slow path: it becomes `LevelRuntimeError`. Every other static code stays
   `LevelError` (no output: tuple layout is a scriptc blocker, union overlap and class instance write no code, mixed
   keys and `checkUnknowns` need an untyped key listing, the rest refuse a feature, a slot or reflection).
2. The parse target spells an untyped member `unknown`, so the decoder is `JSON.parse(v) as WP_<id>` plus restore.
3. The finding still fires at every site: no opt-in halts the build as today. The opt-in is the existing levers
   (`@mion-downgrade-error`, `@mion-expect-error`, `downgradeErrors`). Locality is by type: a type with no untyped
   member keeps no `any` / `unknown` in its types or functions.
4. Tests: diagnostics level rules, wire parse form, a resolver test (untyped type decodes, a clean type stays fully
   typed, both call shapes), the JS halt / downgrade lanes, a scriptc opt-in case.
5. Docs: the static build section of the configuration page, the generated catalog.

## What shipped

- `static-data-untyped` is a `LevelRuntimeError`; every other static emit refusal stays `LevelError` (pinned by
  `TestStaticEmitCodes_OnlyUntypedDowngrades`). No opt-in still halts the build, same code and message. The opt-in is
  `@mion-downgrade-error`, `@mion-expect-error` or `downgradeErrors` (`'*'` included).
- The parse target `WP_<id>` reads an untyped member (`any`, `unknown`, `{}`) as `unknown`, so the JSON decoder of
  such a type is `JSON.parse(v) as WP_<id>` plus restore instead of a throwing stub. `object` reads as itself, so a
  restore passing it through still returns its type. Encoder, validator and validation errors already passed the
  member through. In a union `unknown` swallows the other arms.
- Review fixes: an object whose only index signature the wire drops (`{[k: string]: () => void}`) now reports
  static-data-untyped instead of building silently; a union's `object` arm has no wire test, so its restore picks it
  by index alone (was `if ()`); a static helper whose body never reads its value takes no parameter for it (`{}`'s
  clone). The disk cache format moves to v26.
- The emitter does not read the downgrade set: a type with an untyped member always gets its untyped functions, and
  the build succeeds only once the finding is downgraded. Types with no untyped member keep fully typed functions
  (`TestStaticEmit_UntypedOptIn`, both call shapes).
- The thrown errors slot (`AnyRpcError`, `Record<string, AnyRpcError>`) stays encoder only without the opt-in: a site
  building a JSON decoder or restore function now reports its untyped errorData itself, since the parse target no
  longer refuses it.
- Tests: Go diagnostics, wire printer, resolver; JS `static-untyped-opt-in.test.ts` (no opt-in fails, both levers
  build and answer like emitMode both, the typed case keeps no untyped word); wire types and the typed emit fuzz
  (WT7, WT8) follow the new parse form rule; a scriptc opt-in case `untyped`.
- Measured, scriptc 0.4.17 with gdb (run by the orchestrating session; the install was refused here): the `untyped`
  case's native output equals Node's, and each document still takes scriptc's FAST typed JSON parse, not the slow
  one the todo expected. Its parse target keeps every member, `WP_ = {name: string; born: string; extra: unknown;
  meta?: unknown}`, and the restore copies `extra` and `meta` through, so nothing is dropped. The diagnostic, the
  docs and the scriptc test say so; none claims the untyped path is slower.
- Docs: configuration page, static build section (opt-in and cost; the stale "errorData dropped" text fixed), the
  generated diagnostics catalog.
- Found and fixed: the typed emit fuzz failed on seeds 0x1234abcd and 0x0badf00d, on `main` too. A brand
  (`string & {__brand: 'x'}`) is now cast in static decoders and an `any` in one is static-data-untyped; a static
  encoder leaves out an `undefined`-valued index key; the fuzz no longer marks a plain JSON union of two object shapes
  as having no parse form. Each shape is a fixed test.
