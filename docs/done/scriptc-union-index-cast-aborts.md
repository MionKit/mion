---
type: fix
spec: guidelines
status: done
created: 2026-12-14
---

# scriptc 0.5.1: a wrong union index in typed JSON aborts the binary

## Problem

A typed JSON parse of a union with atomic and object members, under `--target scriptc`, aborts the native binary on a
wire whose union index names no member, instead of throwing mion's validation error. Node throws.

```ts
import {createJsonParseFn} from '@mionjs/run-types';
interface A { kind: 'a'; at: Date }
interface B { kind: 'b'; n: number }
const parse = createJsonParseFn<A | B | number>();
parse('[2,3]'); // node: throws `union` at `$`; binary: abort
```

Binary output:

```
scriptc: a narrowed value does not have the type its narrowing proved (a type predicate or assertion may be wrong)
```

## Cause

A scriptc bug, not mion's code. The wire type is `[0, number] | [-1, {...}]`. scriptc's checked cast `v as W` accepts
`[2, 3]`: it does not check a tuple slot typed by a number literal. Every `wire[0] === …` arm then fails, and scriptc
aborts when the code reaches the index throw after the narrowing. Standalone repro (no mion), built with
`node_modules/.bin/scriptc build x.ts -o x`:

```ts
type W = [0, number] | [-1, {k: string}];
function f(v: unknown): string {
  let w: W;
  try { w = v as W; } catch (e) { if (!(e instanceof TypeError)) throw e; return 'shape'; }
  if (w[0] === 0) return 'num';
  if (w[0] === -1) return 'obj';
  throw new Error('bad index');
}
console.log(f(JSON.parse('[2,3]'))); // node: throws `bad index`; binary: abort
```

Found while building the typed context-function locals (2026-12-14); present before that change.

## Fix

1. Add it to the scriptc bug registry as bug 16: an entry in `ts-go-runtypes/pkg/target/scriptc_workarounds.json`
   and the repro above as `ts-go-runtypes/pkg/target/testdata/scriptc-bugs/16-literal-tuple-slot-cast-unchecked.ts`,
   in the shape of bug 4 (`04-spread-tuple-parse-unchecked.ts`), with no workaround capability: the wire is intended
   and mion keeps its code.
2. Report it upstream with the other scriptc bugs, with the repro.
3. Pin the limit on the scriptc page of the site, where the typed decoders' wrong-shape behaviour is described: a
   union index no member owns aborts the binary until scriptc checks literal tuple slots.

## Done when

- Bug 16 is in the registry with its repro, and its registry and contracts tests pass.
- The site states the limit; a scriptc release that fixes it turns the entry `fixed: true`.

## Plan: registry entry, repro, guide row (approved 2026-12-14)

- Entry `literal-tuple-slot-cast-unchecked`, bug 16, scope `scriptc`, no capability, no sites, like bug 15.
- Repro `16-literal-tuple-slot-cast-unchecked.ts` in bug 4's comment shape.
- Upstream list counts sixteen bugs.
- The limit is the entry's `guide`: a row of the scriptc page's "Waiting on scriptc Fixes" table, which the contracts
  test ties to the entry, so `fixed: true` names the row to drop.
