---
type: chore
spec: guidelines
status: ready
created: 2026-12-12
---

# Class serializer lookup without the epoch counter

## Intent

Generated encode and decode code for a user class reads three members of the utils object: `csEpoch`,
`getClassSerializer`, `deserializeClass`. The first two are a hand-made cache protocol: a counter bumped on
every registry change, compared on every call. The protocol is spread over the runtime and two places in the
generator. The utils object should hold services only, so shrink this to the least it needs.

`csEpoch` and `getClassSerializer` read shared registry state, so they cannot be pure functions.
`deserializeClass` reads only its arguments, so it can.

Today, per class in a generated function:

```js
let cs_X, cs_X_ep = -1;                          // once per function
if (cs_X_ep !== utl.csEpoch()) {                 // every call
  cs_X = utl.getClassSerializer('X', 'User');
  cs_X_ep = utl.csEpoch();
}
```

## Direction

The implementer plans the details.

1. Slot instead of counter. The registry hands out one stable slot object per `(typeId, className)`. The
   generated factory fetches it once (`const cs_<id> = utl.classSlot('<id>', '<Class>')`) and reads
   `cs_<id>.entry` per call. Register, unregister and clear refresh every slot. Remove `csEpoch`, the `_ep`
   variables and the per-call refresh line.
   - Keep today's behavior: a change takes effect at once on functions already built; exact id first, then
     class name; two classes sharing a name turn the name lane off.
   - The body must still reach the registry only through the `utl` parameter: it is rebuilt from text on a
     client.
   - Pointers:
     - `packages/run-types/src/runtypes/classSerializerRegistry.ts`: the `epoch` counter and its three bumps.
     - `packages/run-types/src/runtypes/rtUtils.ts`: `csEpoch`, `getClassSerializer`.
     - `ts-go-runtypes/pkg/cachegen/typefunctions/class_serializer.go`: `classSerializerLookup`.
     - `ts-go-runtypes/pkg/cachegen/typefunctions/union_flat_layout.go`: a second copy of the refresh line
       (the `cix_` variables).
2. `deserializeClass` as a built-in pure function, reached through the generator's one pure-fn choke point
   (`UsePureFn`). Skip this step if it costs speed or bundle size, and say so in the PR.

Generated code text changes, so expect golden and parity fixtures to move.

## Docs

None, because no page names these members.

## Done when

- `csEpoch` is gone from the runtime, the generator and the tests.
- The class serializer feature tests pass unchanged in behavior.
- Class encode and decode are not slower than before (small bench on the touched cases only).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own.
