---
type: feature
spec: guidelines
size: feature
status: blocked
created: 2026-12-25
---

# scriptc: installed packages fully typed, with no cast

## Size

`feature`: the owner expects a different architecture for how installed packages take part in a build (owner,
2026-12-25). It needs a design before any part can be sized.

## Status

Blocked: it builds on the scriptc strict feature's type rewrites (`CompactJSONShape<T>` to the generated compact wire
type, and `JSONShape<T>` to the generated wire type when that feature needs it). Start once those have merged.
Third-party packages are their own task, outside that feature (owner, 2026-12-25).

## Intent

The scriptc goal holds for installed packages too: no untyped or slow path, no `as any` the user has to write. A
type from a package that reaches generated code must reach scriptc as the exact generated type.

## Context

How it works today:

- The root build generates everything. The app's `mion compile` writes every generated function and type, including
  those for types declared in packages. A package ships none of its own generated modules.
- Two exceptions: pure functions and overrides. A package built with mion ships a `mion-pure-fns/` folder next to its
  bundle; the consuming build compiles what it uses from it (guide page "Pure functions", publishing section). A
  package built without mion and holding pure fn ids fails with `purefn-package-not-built`.
- scriptc compiles an installed package's TypeScript source through the `scriptc` export condition, but mion never
  rewrites that source (guide page "Native scriptc", metadata removal limits). So formats, brands and mion markers
  in package source reach scriptc as written.
- A class from a package built with plain `tsc` fails with `marker-untyped-private-member`; the documented fix is to
  build the package with `mion compile` or ship its TypeScript sources (guide page "JSON round trip").

The problem that started this todo:

- In project files a typed build rewrites `CompactJSONShape<User>` to the generated `C_x` (and possibly
  `JSONShape<User>` to `W_x`). In a package's source or `.d.ts` nothing rewrites it, so the sealed public type meets
  the exact generated type and the typed build fails to type check. The scriptc strict feature lists this as a
  temporary exception: a loud failure, the caller casts `as any`. This todo removes the exception.

Ideas discussed and not taken (owner, 2026-12-25):

- **Refuse packages not built typed:** a scriptc build errors on a needed package not built by `mion compile` with
  typed output. Not taken as is: packages ship no generated modules today, so "built typed" has nothing to point at.
- **Copy package source into the gen folder, rewritten:** the root build writes a rewritten copy of each package's
  source and hands scriptc the copy. Owner: copying source into generated output is not the right design.

The owner's direction: a different architecture is likely needed for how package types and package source take
part in a scriptc build.

## Direction

1. Design first: how a package's types reach scriptc as the exact generated types, without copying package source
   into generated output and without a user cast. Look at what packages already ship (`mion-pure-fns/`, typed rows,
   overrides) and at the `scriptc` export condition.
2. Cover every package case that touches generated code: `CompactJSONShape<T>` / `JSONShape<T>` in package types,
   metadata and formats in package source, classes, pure functions.
3. Plain and non-scriptc typed builds keep working with packages built without mion.
4. Then split into parts, each sized, per the feature workflow.

## Done when

- A scriptc build using a package whose types hold `CompactJSONShape<T>` or `JSONShape<T>` builds with no cast.
- The scriptc strict feature's installed-package exception is deleted from its list.
