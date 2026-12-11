---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# scriptc: class serializer registration compiles, then registered classes get typed code

## Intent

Under `--target scriptc` the generator skips the class serializer registry: every user class encodes, decodes and
parses through its structural (plain object) path, fully typed. That is only right for a class with no
`registerClassSerializer` handler. A scriptc user who registers a handler cannot compile it today, so the
registry is unusable there.

Repro, scriptc 0.5.1, `scriptc build --strict --tier static-only`:

```ts
import {registerClassSerializer} from '@mionjs/run-types/runtime';
export class Plain { a = 1; b = 'x'; }
registerClassSerializer(Plain, {deserialize: (data) => { const p = new Plain(); p.a = data.a; p.b = data.b; return p; }});
```

```
error SC2009: values of type 'ClassSerializerHandler<T> | undefined' cannot be compiled: the union shape is
supported, but its arm 'ClassSerializerHandler<T>' does not compile: the record shape is supported, but its
member 'deserialize(data)' has type 'unknown extends T ? T : T extends DataOnlyStripped ? never : ...', which
does not compile
```

Without `--strict` it builds, with SC6104 dynamic slots on the handler and on `handler?.deserialize`.

## Direction

The implementer plans the details. Two steps, in order:

1. Make the registration compile statically. Either reshape the handler types in
   `packages/run-types/src/runtypes/classSerializerRegistry.ts` (`ClassSerializerHandler<T>`, the
   `registerClassSerializer` overloads: `deserialize: (data: DataOnly<T>) => T`) so scriptc accepts them, or, if
   it is a scriptc limit on conditional types, write the exact repro above up for the scriptc repo and keep the
   mion side as close as scriptc allows.
2. Typed registry under scriptc: a registered class calls its handler through a typed lookup, and its wire type
   comes from what `serialize` returns (today `W_<id>` of a class is its data shape). The class arms are in
   `ts-go-runtypes/pkg/cachegen/typefunctions/class_serializer.go` (`registryClassName` gates the registry off
   under scriptc), `parse.go`, `typed_wire.go`, `noop_types.go`, `union_flat_layout.go` (`atomicEncodeDispatch`).
   Cover every registration shape:
   - No handler (auto `new cls()` for a zero-arg class) or `deserialize` only: the wire type is the data
     projection, and `deserialize` is called through a typed entry.
   - A typed `serialize`: read its return type at the marker site (the checker sees the object literal passed,
     not just the declared `unknown`). This is a scanner change.
   - A `serialize` typed `unknown` / `any`, or a handler the checker cannot read: print `unknown` and let the
     scriptc build report it.
   Once registration works, delete the `marker-scriptc-class-serializer-ignored` warning
   (`class_serializer_reg.go`), its catalog row and its example.

Two runtime-library dynamic-tier findings show up under `--strict` once a class sits in a union decoder
(`createJsonDecoderFn<Plain | {z: number}>()`), before and after the scriptc registry skip:

- `class.branchPropertiesOrEmpty:Plain` (`src/runtypes/entryTuple.ts`, the `relAt` row read): "an untyped
  callback receiving `Plain` values".
- `method.value:%%Error.toString` (`src/runtypes/classSerializerRegistry.ts`, the `deserializeClass` copy loop):
  "an untyped callback receiving `CircularReferenceError` values".

Fix both here: the strict suite then covers a class in a union.

Calling the returned function is itself dynamic under `--strict`: `createJsonEncoderFn<Point>()(point)` and
`createJsonEncoderFn<void>()(undefined)` each add one SC6107 (`dynCall` at the call site) through the public
`JsonEncoderFn<T>` / `DataOnly<T>` types, while the generated encoder modules compile static. Make those calls
static too, then move the unregistered-class and void round trips from `test/features/wireRoundTrip.test.ts` into
the strict suite.

## Docs

Page `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits",
the classes row: say registered handlers work under scriptc. The class serializer guide page states the scriptc
support.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The repro builds with `--strict --tier static-only`, and the strict suite (`features/scriptcStrictFastPath`)
  round-trips a registered class, an unregistered class, a void root and a class inside a union on both
  `getRunTypeId` call shapes, with no pin raised.
- Go tests, paired over both `getRunTypeId` call shapes, pin the typed registry lookup under scriptc, the
  marker-site `serialize` read, a no-handler and a `deserialize`-only registration, and a `serialize` typed
  `unknown` (prints `unknown`).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
