---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-15
---

# scriptc: no computed-key write on an untyped object in runtime code

## Intent

Under scriptc 0.5.1, a computed-key write on an object cast to a record from another type
(`(x as Record<string, unknown>)[key] = value`) makes every class method call in the program dynamic (scriptc bug 30,
`computed-write-class-dispatch`). The class rebuild no longer writes that way. Other runtime code still does, so any
program that calls a run-types factory keeps every class method dynamic, `MockRandom` included.

Minimal probes (`Foo.twice` dynamic or not, scriptc 0.5.1, `--strict --tier static-only`):

| Write                                                           | Program-wide effect | Writer itself |
| --------------------------------------------------------------- | ------------------- | ------------- |
| `(target as Record<string, unknown>)[key] = v` (target unknown) | yes                 | dynamic       |
| `(typed as unknown as Record<string, unknown>)[key] = v`        | yes                 | dynamic       |
| `const r: Record<string, unknown> = {}; r[key] = v`             | no                  | dynamic       |
| `Record<string, number>`, `Record<'a' \| 'b', number>`, `Map`   | no                  | static        |
| named write `(target as Record<string, unknown>).a = v`         | no                  | dynamic       |
| computed read `(target as Record<string, unknown>)[key]`        | no                  | dynamic       |

The trigger is a computed write into an object typed by a cast. A declared record, a typed record or a Map is safe.

## Direction

- Give each site below a safe form from the probe: a declared record built in place, a typed record, a Map, or
  named writes generated per shape.
- Sites found by `scriptc coverage --explain-dynamic` (`dyn.bagSet` / `dyn.keySet`) on
  `features/scriptcStrictClassSerializer` plus a `MockRandom` call:
  - `packages/run-types/src/runtypes/entryTuple.ts`: the relation write in `wireBundleRelations`
    (`target[RUN_TYPE_REL_KEYS[slot]] = ...`, target cast from a `RunType`) and the field copy in
    `runTypeEntryFromRecord` (`runType[field] = fields[field]`, a cast object).
  - `packages/run-types/src/standard/jsonSchemaDoc.ts`: `out.additionalProperties = false` on the cast `out`.
  - The generated circular-error code (`.mion/types/Eq2V_*`, `dyn.propertyKey`).
  - `packages/run-types/test/util/nativeRunner.ts`: the harness's own writes (test only, lower priority).
- Check with the same probe: a strict build of a suite plus a `MockRandom` call lists no `MockRandom.*` function.
- Catching a new untyped computed write needs type info (is the target a cast?), so a regex test cannot do it.
  Consider a lint rule if one fits the `mion/*` rules.
- Once no site is left, drop the `scriptc-allow SC6107` mark on the `tupleToRecord` write in `entryTuple.ts` if the
  strict pins allow it.

## Done when

- A strict scriptc build of a suite that calls a run-types factory and a `MockRandom` method lists no class method as
  dynamic; no strict pin rises.
- Node behaviour unchanged (existing suites green).
