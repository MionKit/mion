---
type: feature
spec: full-plan
status: blocked
created: 2026-12-02
---

# Map number formats that fit in 32 bits to the native integer type

Part 6 of the native compile plan: [the general plan](../scriptc-native-compile-plan.md), "Work split" item 6 and
blocker 4 "Int32". Paths are from the repo root. `typefunctions/` means
`ts-go-runtypes/pkg/cachegen/typefunctions/`, `numeric/` means `typefunctions/formats/numeric/`, `resolver/` means
`ts-go-runtypes/pkg/compiler/resolver/`.

> ⚠️ **Decide before starting: build this at all?** Ask the user first. Do not start on the plan below without a yes.
>
> - scriptc's `Int32` is not a data type. It is a build time check on one slot. scriptc already stores a value in
>   32 bits whenever it can prove it, with or without the annotation: same machine code either way.
> - It is refused inside interfaces and type aliases, which is where all mion data types live.
> - Everything that comes from `JSON.parse` is a float, so request data never becomes an integer today.
> - Measured gain of the one position that can be mapped: none, in memory or time (see "Measured gain").
> - Cost: a new option, a type-only dependency, and `-0` becomes `0`.
> - For building it: the fit rule and the per-target table would be ready if scriptc later lets a typed parse
>   produce integers or accepts the contract on record fields. Against: it can be added then, when there is a gain.
> - Choices: build as planned, build only the fit rule + table + user docs, or park it until scriptc changes.

**Blocked.** It needs two other pieces of work first. Each is named by what it does:

- **Static function emit.** Emit mode `static`: plain typed generated functions that name the printed types
  `T_<id>` (data), `W_<id>` (wire), `WP_<id>` (safe `JSON.parse` target) and, for every route params list, the
  params form `TP_<id>`: an object keyed by position, `{'0': A; '1'?: B; '2': C[]}` (a missing optional is a
  left out key, read as `undefined`; the rest is one array member). Without it there is no native build.
- **Static router files.** `<genDir>/router/bodies.generated.ts` and `<genDir>/router/calls.generated.ts`. Each
  caller of the calling file decodes the params (`const p = decodeParams(…)`, typed `TP_<id>`), validates them,
  and calls the handler with `h(ctx, p[0], p[1], ...p[2])` (TypeScript reads key `'0'` through `p[0]`). The
  only place where v1 writes a native integer is in that file (see "Results").

Words used here:

- **scriptc**: the Vercel Labs TypeScript to native compiler (v0.4.17 here). No JS engine inside.
- **Contract**: a scriptc type that adds a build time promise. `Int32` from `@scriptc/types` promises "every value
  stored here is a signed 32-bit integer". scriptc must prove it or the build fails.
- **Slot**: one place that holds a value: a variable, a parameter, a function result, a class field.
- **Native integer**: the integer type of the target compiler. For scriptc: `Int32`.
- **Fits**: a mion number format whose validator only lets whole numbers from -2^31 to 2^31-1 through.

## Problem

Platforms that compile TypeScript use a 32-bit integer type for whole numbers. Each platform has its own type.
mion already knows which numbers are small whole numbers: the number formats
(`packages/run-types/src/formats/numberFormats.ts:37-60`). Today a native build treats all of them as `number`
(a 64-bit float).

Wanted (user's words): "map all our run types that fit in an int32 to the types used by the platform; each
platform uses its own type". And, after learning scriptc's limits: "map whenever we can, but must be sure mapping
works and is tested for every supported scenario".

What stands in the way:

- scriptc checks its `Int32` contract only on a variable, a parameter, a class instance field or a function
  result, and only when the name is written directly there. Not inside interfaces, type aliases, unions, tuples or
  type arguments.
- A number from `JSON.parse` is a float. scriptc accepts it in an `Int32` slot only after a conversion it can see,
  like `x | 0`. That conversion cuts fractions and wraps big numbers, so it may run only AFTER mion's validator
  said the value is a whole number in range.
- mion has its own type named `Int32` (`numberFormats.ts:57`). It is `number & brand`, not scriptc's type.

## What scriptc really does (experiments, 0.4.17, Linux x64)

All files are in `/tmp/claude-0/-home-user/83923e16-03c0-5b19-a1d8-f987073612b3/scratchpad/try/i32/`. Scratch
only, they may be gone. Each was built with `scriptc build`. Two outputs were read as proof:

- `--emit ir`: a JSON file. Its `contracts` key lists every contract scriptc accepted:
  `int32Locals`, `int32Params`, `int32Returns`, `int32Fields`, `int32Elements`.
- `--emit llvm`: the low level code. A 32-bit slot shows as `i32` (`alloca i32 ; a0`, `%sc_o_User = type { i64,
  i32, ptr }`), a float as `double`.

### Three findings that shape the plan

1. **The contract is a check, not a switch.** scriptc already stores a slot in 32 bits whenever it can prove every
   value is an int32, with or without the annotation. The same program with `Int32` and with plain `number` gives
   the same LLVM text: a parameter (`c0` / `c1`), a class field (`e0` / `e1`, both `{ i64, i32, double }`), an
   array (`k1` / `k1n`, 0 lines differ). What the annotation adds: the build fails when the proof is lost.
2. **Data parsed from JSON is always floats.** An object member is a `double` even when every store is an int
   (`f0`: `{ i64, double, double }`). An array that can come from `JSON.parse` is 8 bytes per item (`n5`). No
   contract can be written there (rows 10 to 17 of the table).
3. **A handler is a function held as a value**, so its parameters are `double` and the contract is refused there
   (`g2`, `g3`). mion handlers are always held as values (the routes object).

So in generated code a mion number can sit in a 32-bit slot in exactly one place: a local variable at the call
site, after validation, just before it is handed to the handler as a float again.

### Results per position

"Mapped" = v1 writes the native integer there. Evidence is the probe file and what scriptc said.

| # | Position | Mapped | Generated code | scriptc evidence |
| --- | --- | --- | --- | --- |
| 1 | The user's handler parameter | no | unchanged | `g2`: SC7003 "used as a value, so its callers are not all visible". `g3`: `double %p_sc_l_a_0` |
| 2 | Local at the generated call site, required fixed param, after validation | **yes** | `const a0: NI32 = p[0] \| 0;` then `h(ctx, a0 as …)` | `mb`, `r1`, `t1`, `t2`: `int32Locals: ["m1\u0000a0.0"]`, `%sc_l_a0_0 = alloca i32`, then `sitofp i32 … to double` at the call |
| 3 | Optional handler param (`b?: Int8`) | no | `p[1]`, the optional key of the params form (`number \| undefined` when read), unchanged | `j3`: SC7003 "optional and union types are not int32 slots" |
| 4 | Rest handler param (`...ids: Int8[]`) | no | `...p[2]`, the one array key of the params form, unchanged | `k3`, `k2`: SC7003, the array reaches a function value |
| 5 | Local inside a generated function (validator, prepare, restore) | no | unchanged | Accepted by scriptc (`h1b`: `alloca i32 ; id`), but no generated body keeps a validated number in a local. Converting before the check would hide a bad value |
| 6 | Loop counter, array index | no | `for (let i = 0; i < v.length; i++)` unchanged | Already 32-bit without annotation (`h1n.ll`: `alloca i32 ; i`). With it: SC7002 on `i++` (`j1`), it needs `i = (i + 1) \| 0` |
| 7 | Array length | no | unchanged | `j1`: SC7002 on `v.length`. A string length is accepted |
| 8 | Parameter of a generated function | no | unchanged | Accepted (`c1`: `define internal i32 @sc_f_f.i32(i32 …)`). But a validator input must stay unconverted, and the other families take the whole params object |
| 9 | Result of a generated function | no | unchanged | Accepted (`h1b`: `define internal i32 @sc_bf_firstId.i32`). No family returns a validated number: for a number every JSON family is the identity |
| 10 | Object member: interface, type literal, any `T_` / `W_` / `WP_` module | no | `number` | `b1`, `h6:4`: SC7006. Layout stays `double` (`f0`) |
| 11 | Type alias | no | `number` | `c4`: SC7006 |
| 12 | Array items parsed from JSON (`Int8[]`) | no | `number[]` | `h4`: SC7003 "the array can come from dynamic (any or unknown) code" |
| 13 | Array copied item by item into a new `Int32[]` | no | not written | Accepted alone (`k1`: `int32Elements`). Refused once it goes to a handler (`k2`: SC7003). The copy also raises peak memory |
| 14 | Tuple item | no | `number` | `h6:7`: SC7006 |
| 15 | Union member (`Int8 \| string`) | no | `number` | `h6:10`: SC7006 |
| 16 | Map and Set values, index signature value, nested array | no | `number` | `h6:8`, `:9`, `:14`, `:11`: SC7006 |
| 17 | `number \| undefined`, `number \| null` | no | `number` | `h6:5`, `h6:15`: SC7006 |
| 18 | Class instance field | no | not written | Works in user code (`k4`: `{ i64, i32, ptr }`). Refused once an instance reaches an untyped value (`k5`: SC7003). Generated code never builds class instances |
| 19 | Static class field, default param value, `as Int32` cast | no | not written | `h8`: SC7006. `j3`: SC7002. `h7`: SC7006 |
| 20 | Handler return value | no | unchanged | It comes out of a function value as a float (`g3`: the closure returns `double`), and no generated function holds it in a slot of its own |

### The strict gate

A native build is fully typed and fully static (general plan, "The strict rule"): no `any`, no `unknown`. The
gate, the same everywhere in the native work: `scriptc coverage <entry> --tier static-only --fail-on blockers`
exits 0 AND the report has no `in dynamic tier` line (count 0). `--fail-on dynamic` and `--fail-on dynamic-slots`
are not used: they do not prove the rule.

| Probe | What it is | Result under the gate |
| --- | --- | --- |
| `t1` | a typed params tuple, validate, two `NI32` locals, the `Parameters<…>` casts, the handler held as a value, a required brand name | exit 0. 10 of 10 statements static, no `in dynamic tier` line. `int32Locals: ["m1\u0000a0.0", "m1\u0000a1.0"]` |
| `t2` | the form of Plan step 4: decode into the params form for two callers, one with `(a, note?, ...ids)` (probed with that form as a tuple; the object `TP_` is read through the same `p[<i>]` expressions), validate, the `NI32` locals, then `h(ctx, a0 as …, a1 as …, p[2])` and `h(ctx, a0 as …, p[1], ...p[2])` | exit 0. 34 of 34 statements static, no `in dynamic tier` line, 0 functions on dynamic values. `int32Locals: ["m1\u0000a0.0", "m1\u0000a1.0", "m2\u0000a0.0"]`. Same output natively and under Node. The only checked conversions are the typed `JSON.parse` targets |
| `mb` against `ma` | the measured route with and without the mapping | exit 0 for both. 35 and 34 statements, all static, none dynamic |

The mapping itself never writes `any` or `unknown`: its three pieces are a type only import, a local typed
`NI32`, and a cast to the handler's own parameter type.

### Which ways of naming the type count

| Form | Contract checked | Probe |
| --- | --- | --- |
| `import type {Int32} from '@scriptc/types'` | yes | `d1` |
| renamed import `{Int32 as NI32}`, namespace import `sc.Int32` | yes | `d5`, `d6` |
| re-export: `export type {Int32} from`, renamed, through two files, `export type *`, from a package `.d.ts` | yes | `d2`, `q1`, `q4`, `q5`, `q2` |
| alias `type X = Int32` in a compiled file | build error SC7006 | `c4` |
| the same alias in a file that is only type imported | silently NOT a contract | `d3` |
| `Int32 & Brand` | SC7006 | `g4` |
| a binding typed with mion's branded format | compiles as a plain number. It cannot carry the contract, but scriptc still stores it in 32 bits when it can prove it | `g0`, `g6`, `k6` |

Two things the scriptc docs say that the runs did not confirm: the type file says an array length counts as an
int32 (`j1` says no), and that type aliases are recognised (`c4` says no).

### Values at the edges

`r1`: validate with mion's checks, then `| 0`, then call. Native and Node runs of the same file, 14 bodies.

| Body | Result |
| --- | --- |
| `[-2147483648,-128]`, `[2147483647,127]`, `[1e3,0]` | passed on unchanged |
| `[2147483648,0]`, `[-2147483649,0]`, `[4294967295,0]`, `[1e10,0]`, `[0,128]`, `[1.5,0]` | rejected by the validator before any conversion |
| `[-0,0]` | accepted, and the handler gets `0`, not `-0`. Without the conversion it gets `-0` (`r1p`). This is the one value the mapping changes |
| `[null,0]`, `["1",0]`, `[1]` | Node: rejected by the validator. Native: the typed parse refuses the layout first, answered as `typed-parse-error`. Known difference of every native build, not caused by this work |

NaN cannot arrive: JSON has no NaN, and `Number.isInteger` rejects it anyway.

### Measured gain

One realistic route, 300,000 calls in one process, 5 runs each. Body: a user id and 20 items
`{id: Int32, qty: UInt16, price: number}`. Typed parse, validate, call the handler, stringify.

| Build | Peak memory | Time | Binary |
| --- | --- | --- | --- |
| `ma`: numbers everywhere | 12.97 to 13.10 MB | 1.19 to 1.28 s | 447,752 bytes |
| `mb`: row 2 mapped | 12.98 to 13.15 MB | 1.20 to 1.22 s | 448,072 bytes |
| `mc`: best case a user could write by hand (handler called directly, `Int32` param and locals) | 12.98 to 13.14 MB | 1.18 to 1.30 s | 444,216 bytes |

**No measurable gain, in memory or in time.** The mapped value lives in a register for a few instructions.

Where 32-bit integers do save memory, for scale (not reachable by generated code today):

| Shape | Ints | Floats |
| --- | --- | --- |
| 1,000,000 live objects with two number fields | class fields: 28.3 MB (`n1`) | 36.5 MB (`n2`, `n2c`) |
| one array of 5,000,000 numbers | 21.3 MB (`n3`) | 40.8 MB (`n4`) |

Both need data that never came from `JSON.parse` and never reaches `unknown` or a function value. That is user
code, not generated code.

## Decisions

Said by the user before the measurements, and it holds only if the answer to the block at the top is "build":

- Map wherever scriptc accepts the contract, fall back to `number` elsewhere. Every supported position and every
  fallback gets a test.

Made here, each with its reason. All of them describe the plan IF it is built:

1. **v1 maps one generated position: row 2.** It is the only one where a mion number sits in a slot scriptc
   accepts. The gain is none today (measured). The case for building it anyway: it is small, and it puts the
   rule, the per target table and the tests in place for the day a target lets more positions through.
2. **Rows 5 to 9 and 13 are left alone on purpose.** scriptc already uses 32 bits there by itself, or the mapping
   would cost a copy.
3. **A target option, not a hard wired type.** New option `nativeTarget`, value `scriptc`. Unset: nothing is
   mapped and every output is byte for byte what it was.
4. **The printed types never change.** `T_`, `TP_`, `W_`, `WP_` modules keep `number` (rows 10, 11). So there is no hook
   in the type printer. The hook is one decision function used by the calling file generator.
5. **No conversion without a validator run before it.** The generator writes `| 0` only on a value the caller
   validated in the same function.
6. **`-0` becomes `0`** in a build with a target. Accepted and documented.
7. **User code:** v1 documents how to use the target's type by hand. mion exports no integer type of its own.
8. **No new diagnostic.** A fallback is silent by the user's decision. Bad option values are config errors.
9. **Strict rule (decided by the user for every native build).** Everything this work generates is fully typed:
   no `any`, no `unknown`, and it passes the gate: `--tier static-only --fail-on blockers` and a dynamic tier
   count of 0. **A fallback is always the plain `number` the code had before, never an untyped value.** This
   work adds no named exception of its own.

## Plan

### 1. The rule: which number formats fit

New file `numeric/int32fit.go`, beside the emitter whose checks it mirrors (`numeric/numberformat.go:41-62`).

```go
// FitsInt32 reports whether the validator of a numberFormat lets only whole numbers in [-2^31, 2^31-1] through.
func FitsInt32(annotation *reflection.FormatAnnotation) bool
// NodeFitsInt32 is FitsInt32 for a node: KindNumber with a "numberFormat" annotation.
func NodeFitsInt32(node *reflection.RunType) bool
```

A format fits when ALL hold:

- `annotation.Name == "numberFormat"` (`numberformat.go:16`) on a `KindNumber` node
  (`ts-go-runtypes/pkg/reflection/runtype.go:172`, `:261-264`).
- `integer` is `true`. Then the validator has `Number.isInteger(v)` (`numberformat.go:43-45`), which rejects
  fractions, NaN and both infinities whatever the project's `numberMode` is (`typefunctions/validate.go:367-370`,
  joined with the format check at `:132-141`).
- The params are valid: `ValidateParams` returns nothing (`numberformat.go:105-157`).
- Lower bound: `lo >= -2147483648`, where `lo` is the largest of `ceil(min)` and `floor(gt) + 1` over the params
  that are present. None present: does not fit.
- Upper bound: `hi <= 2147483647`, where `hi` is the smallest of `floor(max)` and `ceil(lt) - 1`. None present:
  does not fit.
- Every bound is a finite number.

Notes for the implementer:

- Read params only with `formats.ReadBoolParam` / `formats.ReadNumberParam`
  (`typefunctions/formats/params.go:16`, `:58`). They unwrap the `{val: …}` form (`params.go:7-12`).
- `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum` are already renamed to the short keys before the
  annotation is stored (`ts-go-runtypes/pkg/cachegen/runtype/typeid/formats.go:133`, `:138-143`). Read the short
  keys only.
- `min` and `gt` CAN both be present when one of them is `0` (`numberformat.go:120-125`, `:186-192`). Both checks
  are emitted, so take the tighter one. Same for `max` and `lt`.
- `multipleOf`, `multipleOfTolerance`, `isCurrency` do not change the answer. `float: true` can never fit (it
  excludes `integer`, `numberformat.go:113-117`).
- A format with whole `multipleOf` and both bounds but no `integer: true` also only accepts whole numbers. v1
  says no to it, to keep one simple rule.

Every alias (`numberFormats.ts:47-60`):

| Type | Params | Fits |
| --- | --- | --- |
| `Integer` | `integer` | no: no bounds |
| `Float` | `float` | no |
| `Positive` | `min: 0` | no: not whole |
| `Negative` | `max: 0` | no: not whole |
| `PositiveInt` | `min: 0`, `integer` | no: no upper bound |
| `NegativeInt` | `max: 0`, `integer` | no: no lower bound |
| `Int8` | `-128` to `127` | **yes** |
| `Int16` | `-32768` to `32767` | **yes** |
| `Int32` | `-2147483648` to `2147483647` | **yes** |
| `UInt8` | `0` to `255` | **yes** |
| `UInt16` | `0` to `65535` | **yes** |
| `UInt32` | `0` to `4294967295` | no: too big |
| `Currency<P>` | `P` plus `isCurrency` | same as `Number<P>` |
| `Number<{integer: true; min: 0; max: 100}>` | | **yes** |
| `Number<{integer: true; gt: -1; lt: 256}>` | | **yes** |
| `Number<{integer: true; gt: -2147483649; lt: 2147483648}>` | | **yes**: the edges are excluded |
| `Number<{integer: true; min: -2147483648.5; max: 2147483647.9}>` | | **yes**: a whole number inside is in range |
| `Number<{integer: true; min: 0; max: 2147483648}>` | | no |
| `Number<{integer: true; gt: -2147483650; max: 0}>` | | no |
| `Number<{integer: true; min: 0; gt: 5; max: 10}>` | | **yes**: both lower checks present, tighter one used |
| `Number<{min: 0; max: 10; multipleOf: 1}>` | | no in v1 |
| `PositiveInt` with a max, written `Number<{integer: true; min: 0; max: 9}>` | | **yes** |
| plain `number`, a number literal, an enum, `bigint` formats | | no: not a number format, out of scope |

### 2. The per target table and the option

New file `ts-go-runtypes/pkg/constants/nativetarget.go`, beside the emit mode enum (`constants.go:444-484`):

```go
type NativeTarget string
const (
	NativeTargetNone    NativeTarget = ""
	NativeTargetScriptc NativeTarget = "scriptc"
)
func (target NativeTarget) Valid() bool
// NativeIntType is how one target spells its 32-bit integer in generated code.
type NativeIntType struct {
	Module  string // "@scriptc/types"
	Name    string // "Int32"
	Local   string // "NI32": the name generated code imports it under
	Convert string // "%s | 0": turns a validated number into a value the target can prove
}
// Int32Type returns the target's row, ok false when the target has no 32-bit integer type.
func (target NativeTarget) Int32Type() (NativeIntType, bool)
```

- One row today. A later target (for example Bun precompiled) adds one constant and one row. Nothing else is
  built for other targets now.
- `Local` is `NI32`, never `Int32`: generated files must not hold a bare `Int32` that a reader could take for
  mion's. Type modules already spell mion's formats through the `TF` namespace, as `TF.Number<{…}>`
  (`ts-go-runtypes/pkg/convert/printtype.go:164-188`), so the two names never meet. A renamed import is still a
  contract (`d5`).
- The import line is `import type {Int32 as NI32} from '@scriptc/types';`. Type only, erased under Node and Bun.

The option:

- CLI flag `--native-target <name>` next to `--emit-mode` (`ts-go-runtypes/pkg/cli/cli.go:161`), usage text
  (`cli.go:52`), tsconfig plugin key `nativeTarget` (`ts-go-runtypes/pkg/cli/config.go:36`), merged like
  `emitMode` (`ts-go-runtypes/pkg/cli/buildconfig.go:79-80`).
- Checked where the emit mode is checked (`cli.go:321-322`): an unknown name, or a target with an emit mode other
  than `static`, prints one line and exits. Not a diagnostic.
- Carried as `resolver.Options.NativeTarget` beside `EmitMode` (`resolver/resolver.go:88`, set at `cli.go:382`).
- devtools: `nativeTarget?: 'scriptc'` beside `emitMode` in `packages/devtools/src/core/unplugin.ts:58` and
  `core/resolver-client.ts:39`, forwarded like `--emit-mode` (`resolver-client.ts:486`). The mion preset
  (`packages/devtools/src/options.ts:34`, `:100`) does not take it: it does not take the static mode either.

### 3. One decision function, one row per position

New file `typefunctions/native_int.go`. `resolver` already imports `typefunctions` (`resolver/dispatch.go`).

```go
type NativeIntPosition int // one constant per row of the results table
// NativeIntSlot says how to write a number at a position: the annotation and the conversion, or ok false = plain number.
func NativeIntSlot(target constants.NativeTarget, node *reflection.RunType, pos NativeIntPosition) (slot NativeIntType, ok bool)
```

- One switch over the position, one arm per position (the visitor rule in `ts-go-runtypes/AGENTS.md`). The mode
  check (`target` unset) is inside, not before the switch.
- v1: only the arm of row 2 can answer yes, and only when `numeric.NodeFitsInt32(node)`. Every other arm answers
  no and carries a one line comment with the scriptc code that refuses it.
- Every later emitter that wants a native integer asks this function. No emitter tests number params by hand.
- This file is where the next target or the next scriptc release changes an answer.

### 4. The calling file

Change in the calling file generator of the static router work (`resolver/routergen.go`, its member callers).

For each handler param of a route, a middleware or a headers middleware, in declared order, ask
`NativeIntSlot(target, paramNode, PosCallArgument)`. `paramNode` is the tuple member's type node of the params
type. The position constant is chosen from the member:

- optional member (`RunType.Optional`, `runtype.go:93`): the optional position, answer no. In the params form
  `TP_` it is an optional key, read as `X | undefined`;
- rest member (`isRestTupleMember`, `typefunctions/kinds.go:31`): the rest position, answer no. In the params
  form it is the one array key, `[]` when the wire left it out;
- else: row 2.

Before, a static build without a target (the text the static router work writes), for
`sum(ctx, a: Int32, b: UInt8, label: string)`:

```ts [.mion/router/calls.generated.ts]
/** sum */
function m1(ctx: CallContext, wire: WP_p1 | undefined): T_r1 | undefined {
  try {
    const w = memberParams(ctx, 'sum', wire);
    if (w === undefined) throw absentParams('sum', none1, __rt_OBOg_p1);
    const p = decodeParams('sum', w, __rt_Ky89_p1);
    validateParams('sum', p, __rt_Xhuv_p1, __rt_OBOg_p1);
    return routes.sum.handler(ctx, p[0], p[1], p[2]);
  } catch (e) {recordUndeclaredError(ctx, 'sum', e instanceof Error ? e : nonError()); return undefined}
}
```

After, with `nativeTarget: 'scriptc'`:

```ts [.mion/router/calls.generated.ts]
import type {Int32 as NI32} from '@scriptc/types';
…
/** sum */
function m1(ctx: CallContext, wire: WP_p1 | undefined): T_r1 | undefined {
  try {
    const w = memberParams(ctx, 'sum', wire);
    if (w === undefined) throw absentParams('sum', none1, __rt_OBOg_p1);
    const p = decodeParams('sum', w, __rt_Ky89_p1);
    validateParams('sum', p, __rt_Xhuv_p1, __rt_OBOg_p1);
    const a0: NI32 = p[0] | 0;
    const a1: NI32 = p[1] | 0;
    return routes.sum.handler(ctx, a0 as Parameters<typeof routes.sum.handler>[1],
      a1 as Parameters<typeof routes.sum.handler>[2], p[2]);
  } catch (e) {recordUndeclaredError(ctx, 'sum', e instanceof Error ? e : nonError()); return undefined}
}
```

And for a params list with an optional and a rest param, `tag(ctx, a: Int32, note?: string, ...ids: Int8[])`,
where `p` is `TP_p2 = {'0': number; '1'?: string; '2': number[]}`. Only the required fixed param is mapped:

```ts
    const a0: NI32 = p[0] | 0;
    return routes.tag.handler(ctx, a0 as Parameters<typeof routes.tag.handler>[1], p[1], ...p[2]);
```

Rules:

- The local is named `a<index>`, index = position in the params list. Declared right after the
  `validateParams` line of the same caller, never before it.
- The source expression is always `p[<index>]`: the decoded and validated params, typed `TP_<id>`, the object
  keyed by position. It carries no cast, so nothing needs wrapping. The mapping never reads the wire value
  `w` and never touches an untyped value.
- Strict rule: the only text this step may add is the type only import, `const a<i>: NI32 = p[<i>] | 0;` and
  `a<i> as Parameters<typeof <handler>>[<n>]`. No `any`, no `unknown`. When a slot is not mapped the generator
  writes exactly the typed expression it wrote before: `p[<i>]`, or `...p[<i>]` for the rest.
- The argument is `a<i> as Parameters<typeof <handler>>[<n>]`, with `n` = the handler's own param index (context
  and a headers subset come first). Why the cast: a format with a required brand name
  (`packages/run-types/src/runtypes/typeFormat.ts:21-27`, `:39-41`) does not accept a plain `number` (`s2`:
  "Argument of type 'number' is not assignable"). The cast compiles, stays 32-bit and is not a checked
  conversion (`t1`, `t2`).
- **One more allowed `as` form.** The static router work allows only two `as` forms in the calling file (on a
  `JSON.parse` call, and the raw handle casts) and its golden test, its source check and its fuzz rule fail on
  any other. This work adds a third to those three checks, `a<i> as Parameters<typeof <handler>>[<n>]`, allowed
  only in a build with a target and only with an `a<i>` local as its operand.
- The import line is written once, and only when at least one slot of the file is mapped.
- A fitting format always has checks, so its validator is never the identity, and "after validation" always
  holds. The generator still refuses to write a conversion when it wrote no `validateParams` line for that
  caller, and a Go test pins it.
- Nothing else in the file changes. The bodies file never changes.

### 5. The `@scriptc/types` package

- It is type only: one `.d.ts`, no runtime code, no dependencies (`@scriptc/types@0.4.17`, 18 kB unpacked).
- **No `@mionjs/*` package depends on it**, not even as a peer. Generated code lives in the user's project, and
  the user who builds with scriptc installs `scriptc` and `@scriptc/types` there. The docs say so.
- **This repo:** one root `devDependency`, exact pin `"@scriptc/types": "0.4.17"`. It is needed so `tsc` can type
  check a generated tree in the tests that run everywhere. Rules that apply (`packages/AGENTS.md`,
  "Dependencies"): dev dependencies live at the root, all exact pinned.
- **Release age.** Installs refuse versions younger than 30 days (`pnpm-workspace.yaml:37`). 0.4.17 was published
  on 2026-11-26, so it installs from 2026-12-26. Never add a `minimumReleaseAgeExclude` entry for it. If this is
  built earlier, wait, or pin the newest version that is old enough after reading its `index.d.ts` (it must export
  `Int32` as `number`). Older versions were not checked here.
- The opt in scriptc tests use the `@scriptc/types` that sits beside the binary named by `MION_SCRIPTC_BIN`, not
  the repo's copy, so compiler and types always match.

### 6. Nothing else may move

- **Type ids and fn hashes:** the option is read only by the calling file generator. It never reaches the type
  id, the fn hash, the build version or an entry key.
- **Disk cache:** no function module text depends on the target in v1, so the fingerprint
  (`ts-go-runtypes/pkg/cachegen/diskcache/fingerprint.go:52-74`) does not get the target. The day a function body
  asks `NativeIntSlot`, the target joins the fingerprint inputs in the same change, with a new version line.
- **Other modes:** `code`, `functions`, `both`, `ts` never see the option (config error). A `static` build without
  a target writes byte for byte what it wrote before this work.
- **Both wire modes** (`transformMode: 'go' | 'edits'`): untouched, no source rewrite changes.
- No trace rule: nothing reads an older name, there is no fallback path.

### 7. User code: how to get native integers by hand

What works, each line was built (`g5`, `k4`, `q2`):

```ts
import type {Int32 as NativeInt32} from '@scriptc/types';
import type {Int32} from '@mionjs/run-types/formats';

const routes = {
  count: mion.route((ctx, start: Int32): number => {
    const from: NativeInt32 = start | 0;    // mion validated `start`, so `| 0` changes nothing
    return countFrom(from);
  }),
};
function countFrom(from: NativeInt32): number { … }   // called directly: the contract holds
class Cursor { pos: NativeInt32; … }                  // a class field, as long as no instance reaches unknown
```

What does not work, and why:

- A handler parameter typed with scriptc's `Int32`: refused by scriptc (SC7003, `g2`). Worse, mion reads it as a
  plain `number`, so the whole number and range checks are gone. The docs warn about it.
- A member of an interface or of an object type: SC7006.
- `const n: NativeInt32 = start` without `| 0`: SC7002 (`g5`), scriptc does not trust the mion brand.

Not in v1: a mion export that turns into the target's type. A re-export would still be a contract (`q2`), but it
would make a mion package depend on one target's types. See open question 3.

### 8. Phasing

1. The rule and its tests (step 1). No behaviour change. This part does not need the blocking work.
2. The table, the option, the config errors (step 2).
3. The decision function and the calling file change (steps 3, 4), with the Go golden tests and the JS tests.
4. The opt in scriptc tests, the fuzz rules, the docs.

## Tests

The user's bar: one test per supported position, one per fallback, edge values, every alias.

### Go, run everywhere

- `numeric/int32fit_test.go`:
  - `TestFitsInt32_EveryAlias`: one row per line of the alias table in step 1, built from the real param maps.
    Plus: nil annotation, another format name, a `bigintFormat`, params in the `{val: …}` form, invalid params
    (`integer` with `float`, `min` above `max`).
  - `TestFitsInt32_EveryParamHasARow`: loops the `numberFormat` param list
    (`ts-go-runtypes/pkg/schemadoc/leaf.go:80-81`). Each param is marked "changes the answer" or "ignored" with a
    reason, and each mark is checked against the function. A new param with no row fails. Break one row on
    purpose once and watch it fail.
  - Edges: `max` 2147483647 yes and 2147483648 no, `lt` 2147483648 yes and 2147483649 no, `min` -2147483648 yes
    and -2147483649 no, `gt` -2147483649 yes and -2147483650 no, fractional bounds on both sides.
  - The seeded property test of the Fuzzing section.
- `ts-go-runtypes/pkg/constants`: `NativeTarget.Valid`, the scriptc row, an unknown target has no row.
- `ts-go-runtypes/pkg/cli`: flag and tsconfig key merge, the two config errors, the flag reaches the options.
- `typefunctions/native_int_test.go`:
  - `TestNativeIntSlot_EveryPositionHasARow`: loops every position constant. Each has a row: mapped, or refused
    with the scriptc code. Copy `TestNonDataAgreement_EveryKindHasARow`.
  - target unset: every position answers no.
- `resolver/routergen_test.go`, new fixture `native-int` with one handler param per case, golden files with and
  without the target:
  - supported (row 2): `Int8`, `Int16`, `Int32`, `UInt8`, `UInt16`, a custom fitting `Number`, a fitting
    `Currency`, on a route, a middleware and a headers middleware. Each has its `const a<i>: NI32` line after the
    `validateParams` line and the cast at the call.
  - a params list with an optional and a rest param: a required fitting param before them is mapped, and the
    call is `h(ctx, a0 as …, p[1], ...p[2])`.
  - the allowed `as` list: with the target the calling file holds the `Parameters<…>` cast only on `a<i>`
    locals; without the target it holds none.
  - fallback, one param each, text unchanged: `UInt32`, `Integer`, `PositiveInt`, plain `number`, an optional
    fitting param, a rest of fitting numbers, a fitting number inside an object, an array, a tuple, a union with
    `string`, `| undefined`, `| null`, a `Map` and a `Set` value, an index signature value, a class field, a
    fitting return type.
  - a file with no mapped slot has no `@scriptc/types` import. A file with several has it once.
  - strict rule: the text the target adds to a calling file (a line by line diff against the build without the
    target) holds no `any` and no `unknown` keyword, and every fallback param is the same typed expression in
    both builds.
  - no conversion is ever written before the `validateParams` line of its caller.
  - type ids, fn hashes, the build version, every type module, every function module and the bodies file are byte
    equal with and without the target.
  - Marker coverage rule, paired tests: `getRunTypeId<[a: Int32]>()` and `getRunTypeId(value)` give the same id,
    and that id is the same with and without the target.

### JS, run everywhere (Node)

- `packages/devtools/test/compile-cli-static-native-int.test.ts` (new, built like `compile-cli-ts.test.ts`):
  `mion compile --emit-mode static --native-target scriptc` on the `native-int` server project.
  - `strictestTypeCheck` (`packages/devtools/test/helpers/typedEmit.ts:42`) passes over the whole tree. This is
    what needs the root dev dependency.
  - The tree runs under Node. For every supported param kind the edge bodies of the table above
    (lowest, highest, one over, one under, `1.5`, `1e10`, `-0`, `null`, a string) give the same status and body as
    the same project built without the target. The one allowed difference is pinned by its own test: `-0`
    arrives as `0`.
  - A required brand name on a fitting format type checks and runs.
  - `--native-target scriptc` with `--emit-mode ts` exits with the config error.
- `packages/devtools/test/vite/`: a plain adapter passes `nativeTarget` through; the mion preset has no such
  option.
- Add the new helper files to the declared inputs in `scripts/core/test-skip.mjs:41`.

### scriptc, opt in

Runs only when `MION_SCRIPTC_BIN` points at a scriptc binary, else skipped. Same switch as the other native
tests. New file `packages/devtools/test/static-native-int-scriptc.test.ts`.

- **The gate, on every case below that must build:** `scriptc coverage --tier static-only --fail-on blockers`
  exits 0 and the report has no `in dynamic tier` line, with and without the target. The checked conversions
  are the same list in both trees.
- **Supported, one test per param kind of row 2:** the gate passes; `--emit ir`
  lists the local in `contracts.int32Locals`; `--emit llvm` holds `alloca i32 ; a<i>`; the binary answers the
  edge bodies like the Node run of the same tree (bodies the typed parse refuses first are compared on status
  only).
- **Fallback, one test per fallback row of the Go fixture:** the gate and the build pass, `contracts` names no
  slot for that param, and the param is still a typed `number`.
- **Limit guards, one tiny file per refused position** (rows 1, 3, 4, 7, 10 to 17, 19): the build must still
  fail with the code in the results table (SC7006, SC7003 or SC7002). When scriptc starts to accept one, the
  test fails and tells us to map that position.
- **Inference guard:** one file built with and without the annotation gives the same LLVM text (finding 1). When
  that stops being true the annotation has started to matter, and rows 5, 8, 9 are worth another look.
- **User code:** the example of step 7 builds, and its three "does not work" lines each fail with their code.

## Docs

- `container/website/content/02.runtypes/03.type-formats/03.number.md`: new section "Native Integers" after
  "Custom Number Formats" (`:27`). Which formats fit (the short table), that a native build with a target keeps
  them in the target's integer type where the compiler allows it, the `-0` note, and how to use the target's type
  in your own code (step 7), with the warning about using scriptc's `Int32` as a data type.
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: option row `nativeTarget` in
  "Option Reference" (`:9`), one line in the section that describes the static output (added by the static emit
  work): only with `emitMode: 'static'`, needs `@scriptc/types` installed in the project.
- `container/website/content/01.rpc/07.devtools/03.cli.md`: the `--native-target` flag.
- The example in `packages/private-examples/src/guide/type-formats-number.ts` gets the user code block, so the
  docs build type checks it.
- `docs/scriptc-native-compile-plan.md`, blocker 4 and work split item 6: replace "Not decided" with what was
  decided and built.
- `typefunctions/AGENTS.md`: one rule. A native integer is written only through `NativeIntSlot`, and a new
  position needs a row, a scriptc probe and a limit guard. Keep the file under its size limit
  (compact-agent-docs skill).
- `docs/FUZZING.md` and `packages/run-types/test/fuzz/README.md`: the new rules.

Could go stale once this merges: the "Not decided" text of blocker 4 and of work split item 6 in the general
plan, and its reference experiment that only shows the interface case.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Read `.agents/skills/fuzzy-testing/SKILL.md` and `docs/FUZZING.md` first. Two candidates, both with a cheap
oracle.

**The rule (Go, seeded, part of `go test`).** `TestFitsInt32_Property` in `numeric/int32fit_test.go`.

- Input maker: random param maps. `integer` and `float` on or off, each of `min`, `max`, `gt`, `lt` absent or
  drawn from values around the edges (`±2^31`, `±2^31 ± 1`, `0`, `±0.5`, `±2^32`, `±2^53`), random `multipleOf`
  and `isCurrency`. Seeded with `math/rand`, the seed printed on failure, like the property tests in
  `ts-go-runtypes/pkg/convert/fuzz_atoms_test.go`.
- Oracle, a second and simpler way to get the answer: a small test only function evaluates the validator's
  checks directly on a number (the comparisons of `numberConditions`, `numberformat.go:41-62`).
  - **N1 sound.** When the rule says yes, no probe value outside the int32 range and no fraction passes the
    checks. Probes: every edge value above, each plus and minus 1 and 0.5.
  - **N2 not lazy.** When the rule says no and the params are valid, some probe value that is a fraction or out
    of range passes the checks.
  - **N3 stable.** The same params in another key order give the same answer.
- Negative controls: a copy of the rule that forgets `gt`, one that uses `<=` at the upper edge, one that ignores
  `integer`. Each must make N1 or N2 fire.

**The mapping (JS).** Extends the `staticrouter` lane that the static router work adds (random routers compared
with the dynamic router).

- Input maker: add fitting and near miss number formats to the number atoms of the type generator
  (`packages/run-types/test/fuzz/core/typeGen.ts:211-226` has only `TF.Integer` and `TF.Number<{min: 0; max:
  100}>` today): the five fitting aliases, `TF.UInt32`, and random `TF.Number<{integer: true; min; max}>` around
  the edges. Bodies get edge values on those params.
- Rules, on a third build of each round with `nativeTarget: 'scriptc'`:
  - **NI1 same answer.** Status and body equal the static build without a target for every request, after `-0`
    in a mapped param is read as `0`.
  - **NI2 nothing else moved.** Type modules, function modules, the bodies file and all ids are byte equal to the
    build without a target.
  - **NI3 never before the check.** In the calling file every `| 0` line comes after the `validateParams` line of
    its caller.
  - **NI4 strict types.** The targeted tree passes the strictest type check, the lines the target added hold
    no `any` and no `unknown`, and the only new `as` form is the `Parameters<…>` cast on an `a<i>` local.
- Count the rounds that mapped at least one param and the rounds with a fitting param in a fallback position. The
  run fails when either count is zero.
- Negative controls: move one conversion above its validate line (NI3), drop one `| 0` (NI4 keeps passing, so
  this one is caught by NI1 only when a scriptc run is present: note it as not covered under Node), change a
  type module (NI2).

## Open questions

Each has a recommended answer and the plan follows it, except question 1, which the user answers first.

1. **Build row 2 at all?** It gives no measurable gain and turns `-0` into `0`. NOT decided: this is the
   question of the block at the top, and the user answers it before any work starts. The choices: build as
   planned behind the target option, ship only the rule, the table and the user docs, or park it until scriptc
   lets more positions through.
2. **`-0`.** Recommended: accept and document. A whole number format has no use for `-0`.
3. **A mion type for user code** (for example `NativeInt32` re-exported from a `@mionjs/run-types/native`
   entry). It would be recognised by scriptc (`q2`), but the mion package would then need `@scriptc/types` for
   its own type check, and one name cannot serve two targets.
   Recommended: not in v1. Users import the target's type themselves.
4. **Warn when scriptc's `Int32` is used as a mion data type** (a handler param or a member)? mion reads it as
   `number` and the checks are silently gone in a Node build.
   Recommended: docs warning only for now. A diagnostic needs the resolver to look at the written type name,
   because TypeScript drops alias names of `number`. Worth its own small piece of work if users hit it.
5. **Root dev dependency or a one line stub in the test helper** (`export type Int32 = number;` mapped through
   tsconfig `paths`)? Recommended: the real package, exact pinned. A stub can drift from the real file.
6. **Whole `multipleOf` with both bounds but no `integer: true`.** It also accepts only whole numbers.
   Recommended: not in v1. Add a row to the rule and its tests when someone needs it.
7. **Should the target join the disk cache fingerprint now?** Recommended: no, nothing cached depends on it in
   v1 (step 6). It joins with the first function body that reads it.

## Out of scope

- Integer types of other targets (Bun precompiled and others). The table has room, nothing is built.
- 64-bit integers, `bigint`, `UInt32`, floats, `Float32`.
- Number literals and enums.
- Any change to the printed types (`T_`, `TP_`, `W_`, `WP_`) or to the typed parse.
- Calling handlers directly so their parameters could be 32-bit.
- Copying parsed arrays into integer arrays, rebuilding class instances with integer fields.
- Annotating loop counters, indexes and lengths in generated loops.
- A mion integer type for user code, and a diagnostic for scriptc's `Int32` used as data.
- Removing validator checks that the native type would make redundant.

## Done when

- The user answered the block at the top. The lines below are for the answer "build as planned"; a narrower
  answer cuts them down to match.
- `numeric.FitsInt32` answers every row of the alias table, the param coverage test and the property test are
  green, and the negative controls fire.
- `--native-target scriptc` (flag, tsconfig key, plain adapter option) exists only for `emitMode: 'static'`. A
  wrong name or mode is a clear config error.
- With the target, every required fixed handler param whose format fits is read through
  `const a<i>: NI32 = <value> | 0` after its validation, and passed on with the cast. One Go golden test per
  supported param kind.
- Every fallback position of the results table has a Go test that shows unchanged text, and the build passes.
- `NativeIntSlot` has one row per position and the coverage test proves it.
- Strict rule: nothing this work generates holds `any` or `unknown`, every fallback is a typed `number`, and a
  test fails when that changes.
- Without the target, every output is byte for byte unchanged. With it, only the calling file differs. Type ids
  and fn hashes never move. Both `getRunTypeId` call shapes are covered as paired tests.
- Under Node the targeted build answers every edge body like the untargeted one, `-0` aside, and that one
  difference has its own test.
- With `MION_SCRIPTC_BIN` set: every case passes the gate (`--tier static-only --fail-on blockers`, no
  `in dynamic tier` line) like the untargeted tree, each supported case is in
  `contracts.int32Locals` and is `i32` in the LLVM text, each fallback builds, each limit guard still fails with
  its code, the inference guard holds.
- The `staticrouter` lane runs NI1 to NI4 with both counts above zero, quick budget green on the PR.
- `@scriptc/types` is one exact pinned root dev dependency, older than 30 days when added, with no release age
  exception. No `@mionjs/*` package names it.
- Docs listed above are updated.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
