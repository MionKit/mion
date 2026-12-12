---
type: fix
spec: guidelines
status: done
created: 2026-12-11
---

# A static class member's type id changes between runs

## Intent

The same source can give a static member a different type id on each run. Seen with
`TestDeclPrinter_ClassKeepsItsIDWithMembersMethodsAndPrivateFields` (`ts-go-runtypes/pkg/convert/printdecl_test.go`):
`static zero(): Money` serialized to identical node JSON with id `kL0c7CW` on one run and `DLcDUbW` on the next.
Ids must be a pure function of the type: an unstable id breaks caching, generated module names and byte-for-byte
comparisons. The class id itself is stable (it leaves statics out), so nothing visible breaks today, but any consumer
reading a static member's id gets a run-dependent value.

## Direction

- Statics are flagged in `ts-go-runtypes/pkg/cachegen/runtype/modifiers.go` (`member.IsStatic`). Find where a static
  method's id is computed in `cachegen/runtype/typeid/` and what run-dependent input feeds it (likely the
  self-referencing return type `Money` reached through the constructor side, a cycle-entry order, or map iteration).
- Reproduce: serialize the `Money` class above twice in fresh sessions and compare the static member's id.
- Reach, as far as a quick read tells: the disk cache fingerprint (`cachegen/diskcache/fingerprint.go`) hashes build
  options only, never a type id, so it is not affected. Generated module names are not affected either: every type
  printer drops static members before a module key is formed, and the class module uses the class id. Open question
  for the implementer: does any emitter write a cache entry or generated slot keyed by the static member's own id?
- The implementer plans the fix.

## Docs

None, because type ids are internal.

## Done when

- The static member id is identical across repeated runs; a Go test serializes the fixture in two fresh sessions and
  compares every node id, statics included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: stable static order (approved 2026-12-12)

- Cause: a member id hashes `_pr_<class id>_<name>_<index>`. `appendStaticMembers`
  (`ts-go-runtypes/pkg/cachegen/runtype/serialize.go`) ranged over `classSymbol.Exports`, a Go map that also holds
  `prototype`. `prototype` was skipped later but still took an index slot, so a static's index changed per run.
- Fix: collect the statics, drop every symbol the member loop skips (`prototype`, internal names such as `static #x`,
  brand sentinels) before indexing, sort by declaration position then name. Index = nth kept static.
- Reach: static member nodes are written into generated run type cache modules with their own id, so those modules
  were run-dependent too. No class id, module name or disk fingerprint changes. No committed snapshot or fixture
  held a static member id.
- Test: `TestSerialize_StaticMemberIDsAreTheSameEverySession` (`ts-go-runtypes/pkg/convert/printdecl_test.go`)
  serializes a class with five statics in seven fresh sessions and compares every walked node id. Fails without
  the sort. `TestSerialize_DroppedStaticKeepsOtherStaticIDs` pins that a `static #x` takes no index slot.
