---
type: chore
spec: guidelines
status: blocked
created: 2026-12-13
---

# Generated function bodies as a node tree

## Status

Blocked by the owner until scriptc support is finished. Not to be folded into other work.

## Intent

Emitters return nodes (`{code, type}` style: locals, calls, loops, property reads, returns) instead of strings, and
one renderer walks the tree to print JS or TS. A natural evolution of today's string concatenation, but a large
change on its own.

## Why

- Plain JS byte-identical would hold by construction, and every body position would have to carry a type.
- Hoisting helpers and naming deps become tree operations instead of string handling.
- A tree allows passes on top of it before printing (for example debug output or optimisations).
- Large emitter files (`validate.go`, `module.go`, `typed_wire.go`, `walker.go`, `json_prepare_clone.go`, each about
  1,100 to 1,400 lines) mix control flow, string building and type text.

## Scope notes

- Touches every emitter family and the cached processed files (cache format and version).
- Needs its own design proposal (node surface, renderer, cache impact, migration order) before any build, sent to
  the owner.
- Starts from `docs/todos/typed-body-annotations-from-wire-model.md`, whose type printing it reuses.
