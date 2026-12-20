---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-20
---

# Disk cache: a warm hit can keep a stale type module name

## Intent

Found while planning (2026-12-20, main eff0b4c), not yet reproduced by a test. A cached function entry re-checks
its children for hash changes through `ChildRefs`, but `ChildRefs` covers only same-family children. A type id named
inside the entry's TypeScript text (`T_<id>`, and likely `W_` / `C_`) is never checked. After that type's hash
changes, a warm hit keeps the old `T_<id>`; the import scan (`TypeRefsIn` and friends) finds it, `resolve` returns
nil for the old id, the import is dropped, and the generated typed output fails its type check. The JSON composite
cache does no child check at all.

## Direction

- First prove it: a Go test that builds cold, changes one referenced type so its hash moves, builds warm, and shows
  the stale name / missing import (or the type check failure). It must fail before the fix.
- Fix: the entry records the type ids it names as (structural id, hash) pairs, the same shape as `ChildRefs`, and a
  drift in any of them is a cache miss. Same for the JSON composite cache. Bump `FormatVersion` once (stored layout
  changes; read the rule beside it and `.agents/docs/architecture.md` on caches).
- Collect the ids where they are already known today (no new text scan of generated code; the existing scanners
  may supply the list at store time only if no structured source exists, and the PR says why).
- Proof: the new test; the output comparison tool (`pnpm miondevx core output-compare`, cold + warm) prints `SAME`.

## Seam

The feature `generated-code-ast` part 5c2 later replaces the scanners with names collected at render and stores them
in these same caches; it builds on this fix's (id, hash) shape.
