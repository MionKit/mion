---
type: fix
spec: full-plan
size: medium
status: ready
created: 2026-12-18
---

# Mixed-arm metadata is a dev error on every target

## Context

- An object intersected over a union that holds both a primitive (or literal, or builtin class) arm and an object arm
  means two things at once:

  ```ts
  type V = (string | {a: number}) & {x?: number};
  // TypeScript reads it as:
  type V = (string & {x?: number}) | ({a: number} & {x?: number});
  ```

  On the `string` arm `{x?}` is metadata (a string holds no `x`). On the object arm it merges into a real optional
  property: `{a: 1, x: 2}` is valid and the validator checks `x`.
- The cache already follows TypeScript: the union's arms resolve to the same ids as `string & {x?: number}` (a string
  node carrying `x` as type metadata) and `{a: number; x?: number}` (an object literal). Tests pin this for both
  marker shapes (`TestMixedArmsSplitPerArm_Static` / `_Reflect` in `pkg/compiler/resolver`).
- The scriptc metadata strip (`pkg/compiler/metastrip`) cannot write one plain type for it: dropping `{x?}` loses the
  property, keeping it makes scriptc's strict build fail with
  `SC2009: ... its arm 'string & { x?: number | undefined; }' does not compile`. The strip now stops `mion compile`
  (scriptc target only) with the type's location and the split form `string | {a: number; x?: number}`.
- Owner's decision: any `&` that mixes metadata over a primitive arm and an object arm is a **dev error**, on every
  target. It is safe: the type is exotic and the split form says the same thing plainly.
- Owner's second ask: the cache must never create type metadata (`TypeMeta`) unless the type is a clean
  primitive (or literal, or builtin class) + metadata. An object + object `&` merges into one object literal and
  carries no metadata. Today `collapseIntersection` (`pkg/cachegen/runtype/intersection_collapse.go`) only fills
  `TypeMeta` on the primitive/literal branch, and builtin class / array bases with user metadata merge into an object
  literal. `TestTypeMetaOnlyOnPrimitiveBases_*` pins the rule on a table, both marker shapes.
- Not a dev error: an object extended with `&` that is its own union arm.

  ```ts
  type V = string | ({a: number} & {x?: number});        // fine
  type Ext = {a: number} & {x?: number}; type V = string | Ext; // fine
  type V = ({a: number} | {b: string}) & {x?: number};   // fine, objects only
  type V = (string | number) & {x?: number};             // fine, metadata on every arm
  ```

  Run-types' own brands and check sentinels are metadata on every arm, so they never hit this.

## Plan

1. **Detect in the cache, from the checker's union.** The checker already distributed the `&`, so the written
   intersection is gone. The cache sees a union whose arms are intersections. Flag the union when one object member
   (same `*checker.Type`) is metadata in one arm (`typeid.SplitMetadata` puts it in `metadata`) and an object merge
   in another (an arm with no metadata base that holds it). One pass over the arms, one set of "metadata members"
   and one of "merged members", flag on overlap.
   - Same type graph: `(string & T) | ({a: number} & T)` written by hand with a shared `T` also trips it. Accept
     that: it has the same double meaning, and the fix message is the same.
2. **Register the code** with the add-diagnostic skill: name in the `runtype`/type area (e.g.
   `type-metadata-mixed-arms`), `LevelDevError`, `ScopeGraph`, `Headline`/`Summary`/`Fix` naming the split form,
   `Example` + `NestedExample` (the type one object deeper). Emit it through the walker so it reaches every site
   that names the type (`ctx.EmitDiagnosticSlot` / `walker.EmitDiagnostic`). The entry renders an always-throw, as
   any dev error does.
3. **Drop the strip's own stop** once the diagnostic fails the build first, or keep it only if the strip can still
   meet the type (a type no marker site reaches). Decide after step 2: if `mion compile` already fails on every such
   type, delete `mixedArmsError` and its test row; otherwise keep it and say why in one comment line.
4. **Fuzz the metadata rule.** `TestTypeMetaOnlyOnPrimitiveBases_*` (`metastrip_agreement_test.go`) already pins it
   on a table: `TypeMeta` only on a primitive or literal base. Extend the type fuzz that already draws intersections
   (`pkg/compiler/metastrip/fuzz_test.go` or the run-types type fuzz) with the mixed shape and the oracle "this union
   is the dev error, every other drawn type is not".
5. **Docs:** the scriptc guide line on this type (`06.native-scriptc.md`, the tip under "Generated Typed Output")
   moves to the general types page that lists unsupported shapes, since it now fails on Node too. The diagnostics
   catalog page is generated (`pnpm miondevx core codegen all`).

## Tests

- The new code fires for `(string | {a: number}) & {x?: number}`, `(Date | {a: number}) & {x?: 1}`, one object
  deeper, and both marker shapes.
- It does not fire for the four "fine" shapes in Context, nor for `TF.Email | {a: number}`.
- `TestMixedArmsSplitPerArm_*` change: the type now resolves to the dev error, not a union. Rewrite them to assert
  the code.

## Risks

- A user with this shape on Node gets a new build error. Owner accepted it; the fix is mechanical.
- Detection runs on every union of intersections: keep it to one pass, no extra checker calls beyond `SplitMetadata`.
