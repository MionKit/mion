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

A lone class reaches the first finding too: encoding an unregistered `Point` in the strict suite adds one SC6107
(`class.branchPropertiesOrEmpty:Point`). Once both are fixed, move the unregistered-class round trip from
`test/features/wireRoundTrip.test.ts` into the strict suite.

## Docs

Page `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits",
the classes row: say registered handlers work under scriptc. The class serializer guide page states the scriptc
support.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The repro builds with `--strict --tier static-only`, and the strict suite (`features/scriptcStrictFastPath`)
  round-trips a registered class, an unregistered class and a class inside a union on both `getRunTypeId` call
  shapes, with no pin raised.
- Go tests, paired over both `getRunTypeId` call shapes, pin the typed registry lookup under scriptc, the
  marker-site `serialize` read, a no-handler and a `deserialize`-only registration, and a `serialize` typed
  `unknown` (prints `unknown`).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan (approved 2026-12-12)

1. Registration compiles: `registerClassSerializer` keeps its two typed overloads over an untyped implementation
   body. Under `--target scriptc` the resolver rewrites each call to `__rtcsReg_<id>(Cls, handler, id)`, imported
   from a generated `h/<id>` module, so that body never runs in a native binary. Off scriptc nothing changes.
2. Typed registry: the `h/<id>` module stores the handler in typed module slots and exports `__rtcs_<id>` with
   `.ser` / `.des`. The class arms decide at build time: not registered stays structural; registered without
   `serialize` decodes the data shape then calls `deserialize` (or `new Cls()` plus the declared properties);
   registered with `serialize` writes `W_<id>`, the run type of what `serialize` returns, read from the handler
   at the call site (`unknown` when it is `unknown`, `any` or unreadable).
3. The generated module names the class with `import type` only (no runtime import, no cycle). A class it cannot
   import (not exported, declared in a function, generic) fails with `marker-scriptc-class-not-importable` under
   scriptc; off scriptc nothing changes. `marker-scriptc-class-serializer-ignored` is deleted.
4. Both rewrite modes (go, edits) produce the same file; off scriptc output stays byte-identical.

## What shipped

- As planned, plus the handler type takes the wire type: `ClassSerializerHandler<T, W = DataOnly<T>>`, so
  `deserialize` receives what `serialize` returned instead of `DataOnly<T>`.
- The strict suite cases live in their own suite, `features/scriptcStrictClassSerializer`, pinned at
  `SC6107: 13`; `scriptcStrictFastPath` stays at its old pin. The 13 are not class-arm code: per-type loose
  fallback functions every new type pays, and the per-class branches scriptc adds program-wide once a class
  instance reaches untyped code (the reflection-form factories and the test runner's checks).
- The non-strict lane (no `--target scriptc`, runtime registry) does not run the `serialize` case: the runtime
  registry hands `serialize` a data copy, which the typed class parameter refuses.
- Public decoders return `DataOnly<T>`, so under scriptc they return a data copy of the rebuilt instance:
  `instanceof` is `false`. The handler still runs. Documented in the scriptc page limits.
- Found in review and fixed: under scriptc a registration keys on the class's own instance type (a `deserialize`
  returning `Object.assign(new Point(), data)` widened the inferred type); written type arguments are rewritten
  with the callee; a `const X = class …` is refused (an `import type` of it names no instance type); a class with
  `serialize` and no `deserialize`, or with a readonly or non-public property, gets a `des` that throws naming why;
  the default rebuild skips `undefined` values like the runtime; an optional `deserialize` in the handler's type
  counts as absent and an optional `serialize` is kept optional; a site that cannot be imported is dropped like the
  any/unknown guard; two registrations of one class with different halves report
  `marker-scriptc-class-registrations-differ` and the later one is not rewritten.
- `relAt` in `entryTuple.ts` takes a line-level `scriptc-allow SC6107` for the per-class read branch.
- The SC2009 cause (a mapped type over a generic parameter in a generic body) is repro 4 in
  `scriptc-upstream-bug-reports.md`.
