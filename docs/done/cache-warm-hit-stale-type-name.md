---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-20
---

# Disk cache: a warm hit can replay text a cold build would not write

## Intent

Found while planning (2026-12-20, main eff0b4c). A cached function entry re-checks its children for hash changes
through `ChildRefs`, but `ChildRefs` covers only same-family children. Nodes the walk inlined, and the type names it
spelled (`T_<id>`, `W_`, `C_`, `D_`, `__rtcs_`), were never checked. The JSON composite cache did no child check.

## What reproduces

1. **Edit a referenced type, warm build keeps the old `T_<id>`: does not happen.** A type id is a pure function of
   its structural id, and a parent's structural id spells its children's. Editing a child moves every parent id, so
   the parent entry misses on its own key. Checked over emit modes ts / code and both inline modes: 0 of 102 modules
   differ warm vs cold.
2. **Hash collision.** A build where two types share a short hash mints a placeholder id (`x_c<n>_<hash>`) and fails
   with `marker-type-id-collision`, but it still wrote entries spelling `T_x_c1_<hash>`. The next build (collision
   gone after a rename) hits them, the name resolves to nothing, the import is dropped, the typed output fails its
   type check.
3. **First-sight type name.** A node's `TypeName` is not in its structural id. An unnamed object is inlined, a named
   one becomes a dependency call and fills the `typeName` slot. The same shape seen first under an alias in one build
   and as an anonymous literal in the next keeps its id, so the warm hit replays the other build's text: 6 of 7
   modules differed warm vs cold.

## Plan: NodeRefs (approved 2026-12-20)

- The walker records every node it pushes or an emitter resolves (`readNodes`); the entry stores them as `NodeRefs`
  (structural id, hash, type name). A read misses when a live hash or `TypeName` differs. Covers case 3, and any
  inlined node whose id moved.
- A build that minted a collision placeholder writes no entry naming one (`HashLookup.IsPlaceholder`). Covers case 2.
- The JSON composite cache records its root's NodeRef (its baked names and `typeName` come from the root only).
- No new text scan: the names come from the walk itself. The scanners stay import-only.
- `FormatVersion` 30 → 31.
- Tests, failing first: unit tests for hash drift, type-name drift and "placeholder never written"; resolver tests
  for case 2 and 3, each as a static `getRunTypeId<T>()` / value `getRunTypeId(v)` pair; a tripwire that every
  `T_` / `W_` / `C_` / `D_` / `__rtcs_` name in a cached body is one of its NodeRefs.
- Proof: `pnpm miondevx core output-compare` cold + warm prints `SAME`.

## Seam

The feature `generated-code-ast` part 5c2 later replaces the scanners with names collected at render and stores them
in these same caches; NodeRefs already carry the (structural id, hash) it builds on.

## Size

As sized.
