---
type: fix
spec: full-plan
size: medium
status: ready
created: 2026-12-18
---

# Metadata over a primitive and an object arm is a compile error

## Context

- Owner's rule: when the intersected side is KNOWN run-types metadata (marker brands, format brands, check
  sentinels), it is stripped from every arm and is never this error. The error is only for an unknown user member
  that would be metadata on one arm and a real property on another, a union mixing primitive and object arms:
  a registered diagnostic, never a silent metadata object in the cache.
- A follow-up todo will let users declare metadata on both a primitive and an object arm; this todo must not close
  that door (keep the detection in one helper that answers "is this member known metadata").

  ```ts
  type V = (string | {a: number}) & {x?: number};
  // TypeScript reads it as:
  type V = (string & {x?: number}) | ({a: number} & {x?: number});
  ```

  On the `string` arm `{x?}` is metadata (a string holds no `x`). On the object arm it is a real optional property.
- Today the cache follows TypeScript silently: the arms resolve to the ids of `string & {x?: number}` (a string node
  carrying `x` as type metadata) and `{a: number; x?: number}` (an object literal). That is the behaviour to remove.
- The scriptc metadata strip (`pkg/compiler/metastrip`, `mixedArmsError`) already stops `mion compile` on this type
  for the scriptc target, with the location and the split form `string | {a: number; x?: number}`: keeping the
  type as written fails scriptc's strict build (`SC2009: ... its arm 'string & { x?: number | undefined; }' does
  not compile`), dropping `{x?}` loses the property.
- Clean cases stay as they are, and `TestTypeMetaOnlyOnPrimitiveBases_*` (`pkg/compiler/resolver`) pins them for
  both marker shapes: primitive or literal + metadata keeps `TypeMeta`; object, class (`Date`) or array + object
  merges into one object literal with no `TypeMeta`.
- Not mixed (metadata lands on one kind of arm only, or the `&` is inside one arm):

  ```ts
  type V = string | ({a: number} & {x?: number});              // the & is its own arm
  type Ext = {a: number} & {x?: number}; type V = string | Ext; // same, through an alias
  type V = ({a: number} | {b: string}) & {x?: number};         // objects only
  type V = (string | number) & {x?: number};                   // primitives only
  ```

  Run-types' format brands and check sentinels are lifted on every arm (`typeid.SplitMetadata`,
  `isSentinelMember`), so `TF.Email | {a: number}` and a format over a union never hit this.
- Run-types' marker brands DO form a mixed shape, on purpose: the batch-id marker in
  `packages/run-types/src/markers.ts` is

  ```ts
  export type InjectBatchId<Routes> = (string | Readonly<Record<string, string>>) & {
    readonly __rtInjectBatchIdBrand?: Routes;
  };
  ```

  These are mion-owned TS-only tags, not user metadata. The scriptc strip lifts them on every arm through
  `marker.IsBrandProperty` (`pkg/compiler/marker`, built from the marker specs the scanner matches by), so the
  type strips to `(string | Readonly<Record<string, string>>)`. Known metadata, never the error.
- A union arm over a type parameter (`(F | PureFnEntry) & {readonly __rtPureFunctionBrand?: never}`) is a generic
  definition: the strip leaves it as written and strips its uses.

## Plan

1. **Detect in the cache, from the checker's union.** The checker already distributed the `&`, so the written
   intersection is gone. The cache sees a union whose arms are intersections. Flag the union when one object member
   (same `*checker.Type`) is metadata on a primitive or literal arm and also sits in an object, class or array arm.
   One pass over the arms: collect the members `SplitMetadata` lifts off primitive/literal arms, then check the other
   arms' members against that set. Skip known metadata through one shared helper ("is this member known
   metadata": marker brands via `marker.IsBrandProperty`, format brands and check sentinels via the
   `SplitMetadata` checks), used by both the strip and this check.
   - A hand-written `(string & T) | ({a: number} & T)` with a shared `T` is the same type graph and trips it too.
     That is intended: the owner's rule is about the meaning, not the spelling.
2. **Register the code** with the add-diagnostic skill: area of the type pages (e.g. `type-metadata-mixed-arms`),
   an error level (`LevelDevError`: the fix is a change at the reported type), `ScopeGraph`,
   `Headline`/`Summary`/`Fix` naming the split form, `Example` + `NestedExample` (the type one object deeper).
   Emit through the walker so it reaches every site that names the type (`ctx.EmitDiagnosticSlot` /
   `walker.EmitDiagnostic`). The entry renders an always-throw, never a node with silent `TypeMeta`.
3. **The strip's stop:** once the diagnostic fails `mion compile` on every such type, delete `mixedArmsError` and
   its test; if the strip can still meet the type (a type no marker site reaches), keep it and say why in one line.
4. **Fuzz:** extend the type fuzz that already draws intersections (`pkg/compiler/metastrip/fuzz_test.go` or the
   run-types type fuzz) with the mixed shape, oracle: "this union is the error, every other drawn type is not".
5. **Docs:** move the scriptc guide line on this type (`06.native-scriptc.md`, the tip under "Generated Typed
   Output") to the page that lists unsupported type shapes: it now fails on every target. Regenerate the
   diagnostics catalog (`pnpm miondevx core codegen all`).

## Tests

- The error fires for `(string | {a: number}) & {x?: number}`, `('a' | {a: number}) & {x?: 1}`,
  `(number | string[]) & {x?: 1}`, the same one object deeper, both marker shapes.
- It does not fire for the four "not mixed" shapes in Context, `TF.Email | {a: number}`, any
  `TestTypeMetaOnlyOnPrimitiveBases_*` row, nor `InjectBatchId<R>` (must-not-fire: a marker brand).
- A user tag of the marker's shape (`(string | Record<string, string>) & {readonly __batchTag?: R}`) does fire.

## Open for the owner

- `(Date | {a: number}) & {x?: number}`: class and object arms only, so the rule allows it, and the cache merges
  both into object literals. The scriptc strip today stops on it (it writes `Date` for `Date & {x?}` and keeps the
  object arm's `x`). Decide whether the strip should accept it as `Date | {a: number; x?: number}`.

## Risks

- A user with a mixed shape on Node gets a new build error. Owner's call; the fix is mechanical.
- Detection runs on every union of intersections: one pass, no checker calls beyond `SplitMetadata`.
