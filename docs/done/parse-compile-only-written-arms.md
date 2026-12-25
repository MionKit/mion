---
type: chore
spec: guidelines
size: medium
final-size: small
status: done
created: 2026-12-21
---

# Parse compiles only the arms it writes

Shipped inside part 5 of the generated code clean-up
([spec](feature-optimise-generated-code/part-5-never-compile-dropped-work.md)): its sites 3 and 4, and the tree check
over every family. A shadowed arm no longer refuses its type.

## Size

Medium: two emit spots in the Go resolver change what they compile, plus the lost-frame check widened to the
parse families and tests for the unsupported verdict.

## When

Any time: the move of the emitters to code nodes, which had to keep the output byte for byte the same, is done. This
changes the output: a dropped arm took local numbers (`el8`, `el9`), so the code after it renumbers (`el10` becomes
`el8`). The tests are the safety net here, not the output comparison.

## Intent

The parse emitter compiles some child code it then throws away. The work is wasted at build time, and it is the one
thing keeping the parse families out of the lost-frame check: that check flags any compiled child result that never
reaches the printed output, and the thrown-away results trip it. Compile only what gets written, then turn the check
on for parse.

## Context

Since the parse core moved to code nodes, every parse arm returns a node and the walker can tell when a compiled
frame never lands in its parent. A run with the parse families added to the lost-frame list shows two causes (the
union arms and the typed-input walk are nodes already):

- **A scriptc class with its own serializer.** The class arm compiles the structural body (each member), then
  writes only the handler call and the instance check. The structural body is dropped.
- **The index signature loop.** It compiles every signature and pattern property first, then writes:
  - nothing past the first signature with no key pattern (later overlapping ones are shadowed);
  - the pattern arms behind a string signature only when that signature's child code is empty.

  A dropped pattern arm costs about 640 to 750 bytes of compiled text per arm on a small object, never printed.

The owner ruled while parse moved to nodes: "name it as a drop only. Do not change behavior here." So that work only
listed these drops (in a comment beside the lost-frame list) and kept the parse families off the list.

Watch out: an arm that cannot compile returns the "not supported" verdict, and that verdict travels up today even
from an arm that is never written. Compiling fewer arms may turn a type that refuses today into one that compiles.
Decide which answer is right (a shadowed arm never runs, so refusing over it looks wrong) and pin it with a test.

## Direction

The implementer plans the details. Rough shape:

- The index loop decides which signatures and pattern arms it writes before compiling any of them, and compiles
  only those.
- The class arm skips the structural compile when the class has its own serializer under scriptc.
- Check whether the JSON restore families share the same index-loop logic and drop the same arms; fix them the
  same way if so.
- Add the parse families to the lost-frame list and drop the comment that explains why they are off it.

## Docs

None: no user-visible behavior changes, unless the unsupported verdict changes for a shadowed arm. Then the
diagnostics page for that code says so.

## Done when

- The index loop and the scriptc class arm compile only what they write; package tests pass.
- A test pins the verdict for a type whose only unsupported child sits in a shadowed index arm.
- The parse families are on the lost-frame list and the package tests pass with it.
- The output changes only by renumbered locals and dropped dead code. Every test suite is green, and the
  `pnpm miondevx core output-compare` diff is reviewed and explained in the PR.
- Docs and comments simplification passes have run.
