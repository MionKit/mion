---
type: chore
spec: guidelines
status: ready
created: 2026-12-11
---

# Investigate reading the shipped `src` `.ts` instead of the `.d.ts` in mion's compiler and `mion api-types`

## Intent

mion's Go compiler and `mion api-types` read a mion package's `.d.ts` because the packages shipped no
source. `.d.ts` emit loses information (inferred types, function bodies, `private` member types), so several
mechanisms exist only to win it back or to work around it. `@mionjs/run-types` now ships `src/**/*.ts` for
scriptc (each export's `scriptc` condition names it). Find out what reading that source, and dropping the
workarounds, would take.

Plain TypeScript users keep reading the `.d.ts`: a strict NodeNext client pointed at the shipped `src`
fails with 98 errors (TS5097 on the `.ts` import paths, then errors from its own strict flags), since
`skipLibCheck` does not skip a `.ts`. Only mion's own tools would switch.

## What the declaration emit and `mion api-types` do specially today

The declaration emit (`mion compile`, `ts-go-runtypes/pkg/compiler/batchcompile/declarations.go`):

- Every `private` member is written `protected`: tsc erases a private member's type, so a consumer would read
  `any` (`marker-untyped-private-member`). `protected` keeps the type, its imports and the class's nominal check.
- Value splices are kept in the `.d.ts` (`resolver/apiversion.go` `DeclarationReplacements`): the injected
  build version and pure-fn ids, as quoted values importing nothing, since marker arguments import untyped modules
  and would widen inferred types. A splice locator maps errors and `.d.ts.map` back to the source as written.

Built-in pure fns (the package side):

- The dist `.js` of the built-in pure fns ships hollowed (`scripts/core/hollow-builtin-purefns.mjs`). A
  consumer, which sees only the `.d.ts`, gets the bodies from the `mion-pure-fns/` artifact
  (`ts-go-runtypes/pkg/cachegen/purefnindex/`). The shipped `src` is not hollowed.
- Pure-fn types: typed text is built only under emit mode `ts`, so a package built in js mode (run-types included)
  ships a `mion-pure-fns/index.json` without `typedCode`. A `ts` consumer build types each served pure fn from
  the package's shipped `src` instead (`purefnindex` `typedCodeOf`: one typed side program per package; a `src`
  body differing from the artifact hashes to another id). A package shipping no `src` serves its pure fns loosely
  typed.

`mion api-types` (`ts-go-runtypes/pkg/compiler/apitypes/`), which builds the types-only package a client installs:

- Trim (`trim.go`, `items.go`): keeps only the exports carrying a server build version and what they reach,
  statement by statement, augmentations and globals included when kept code reaches them.
- Private cut (`private.go`): private and raw middlewares are cut from routes a `PublicApi<…>` names, mirroring
  the router's private check; a cut declaration also read elsewhere is refused.
- Outside types (`outside.go`): a type from another, non-mion package is printed from the reflected type into
  `_outside/<pkg>.d.ts`, keeping its id, so the client installs none of those packages; lib and `types` reference
  lines are added so the client loads the same platform types. The mion packages stay peers.
- Vendored pure fns (`vendor.go`): other packages' pure fns are copied from their installed artifacts.
- Self-check (`trim.go` `Check`, `ids.go`): the trimmed files are type-checked alone and every API member's
  type id is recomputed; any id that moved fails the build.
- Marker (`apitypesmeta/meta.go`): the package.json `mion.apiTypes` field and a marker file identify the package.
- `packageTypesEntry` (`ts-go-runtypes/pkg/cli/apitypes_cli.go`) reads the top-level `types` entry.

## Direction

The implementer investigates and plans. For each item above, find out whether reading the source removes
it, changes it, or must stay:

- The published types package stays `.d.ts`-only for its clients, so its trim, private cut and outside
  printing likely stay; what may change is where they read from.
- How the resolver would pick the source: the `scriptc` condition (or a mion-owned one), and what happens
  to packages that ship no `src` (every `@mionjs` package but run-types today).
- What shipping `src` in more packages costs: tarball size, and the hollowed-bundle saving.
- Pure fns: whether the shipped `src` could replace the artifact as the source of a package's rows, not only of
  their types, and what reading it costs a `ts` build per package.
- Output: a findings doc (per item: what source changes, what can go, what must stay) and a recommendation.
  Follow-up work becomes its own specs.

## Docs

None for the investigation itself, because it changes no behavior. A follow-up that changes what a
package ships names its page then.

## Done when

- Each item above is listed with whether source removes it and what that takes.
- A recommendation, with the shipped-size and plain-TS-user impact, is recorded for the owner.
- If any code or comment changed: the simplify-comments pass ran on every touched source file, committed
  on its own.
