---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-15
---

# scriptc: no computed-key write on an untyped object in runtime code

## Intent

Under scriptc 0.5.1 a computed-key write on an object cast to a record from another type (`(x as Record<string,
unknown>)[key] = value`) makes every class method call in the program dynamic (scriptc bug 30,
`computed-write-class-dispatch`). The class rebuild no longer writes that way, but other runtime code still does, so
in any program that calls a run-types factory every `MockRandom` method (and every other class method) stays on the
dynamic tier.

Minimal probes (`Foo.twice` dynamic or not, scriptc 0.5.1, `--strict --tier static-only`):

| Write                                                           | Program-wide effect | Writer itself |
| --------------------------------------------------------------- | ------------------- | ------------- |
| `(target as Record<string, unknown>)[key] = v` (target unknown) | yes                 | dynamic       |
| `(typed as unknown as Record<string, unknown>)[key] = v`        | yes                 | dynamic       |
| `const r: Record<string, unknown> = {}; r[key] = v`             | no                  | dynamic       |
| `Record<string, number>`, `Record<'a' \| 'b', number>`, `Map`   | no                  | static        |
| named write `(target as Record<string, unknown>).a = v`         | no                  | dynamic       |
| computed read `(target as Record<string, unknown>)[key]`        | no                  | dynamic       |

So the trigger is a computed write into an object typed by a cast. A declared record, a typed record or a Map is safe.

## Direction

- Give each site below the typed form the probe shows works: a declared record built in place, a typed record, a
  Map, or named writes generated per shape.
- Sites found by `scriptc coverage --explain-dynamic` (`dyn.bagSet` / `dyn.keySet`) on
  `features/scriptcStrictClassSerializer` plus a `MockRandom` call:
  - `packages/run-types/src/runtypes/entryTuple.ts`: the relation write in `wireBundleRelations`
    (`target[RUN_TYPE_REL_KEYS[slot]] = ...`, target cast from a `RunType`) and the field copy in
    `runTypeEntryFromRecord` (`runType[field] = fields[field]`, a cast object).
  - `packages/run-types/src/standard/jsonSchemaDoc.ts`: `out.additionalProperties = false` on the cast `out`.
  - The generated circular-error code (`.mion/types/Eq2V_*`, `dyn.propertyKey`).
  - `packages/run-types/test/util/nativeRunner.ts`: the harness's own writes (test only, lower priority).
- Check with the same probe: a strict build of a suite plus a `MockRandom` call lists no `MockRandom.*` function.
- A check that finds a new untyped computed write would need type info (whether the target is a cast), so no cheap
  regex test; consider a lint rule if one fits the `mion/*` rules.
- Once no site is left, drop the `scriptc-allow SC6107` mark on the `tupleToRecord` write in `entryTuple.ts` if the
  strict pins allow it.

## Done when

- A strict scriptc build of a suite that calls a run-types factory and a `MockRandom` method lists no class method as
  dynamic; no strict pin rises.
- Node behaviour unchanged (existing suites green).
