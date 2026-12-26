---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-26
---

# A pure function whose type has a symbol key breaks the TypeScript output

## Size

`small`: one rule in the Go part that copies types into a pure function's module, and its tests. Nothing new for users.

## Intent

A TypeScript build (`emitMode: 'ts'`, which a native build also uses) must give modules that type-check. Today one parameter with a
branded type is enough to break it, and mion's own string formats are branded types:

```ts
import {registerPureFn} from '@mionjs/run-types/runtime';
import type * as TF from '@mionjs/run-types/formats';

export const isShort = registerPureFn((id: TF.UUIDv4): boolean => id.length < 3);
```

- **Today**: `mion compile --emit-mode ts` reports nothing. The generated module then fails to compile:
  `TS2304: Cannot find name '__rtFormatName'` (also `__rtFormatParams`, `__rtFormatBrand`). A scriptc build stops on the same names.
- **Should be**: the generated module compiles.

The first case found was `StringParams`, with `Cannot find name 'formatPatternBrand'`. It is the same bug.

## Context

Verified on 2026-12-26, end to end: `mion compile --emit-mode ts`, then `tsc` with `strict`, `noUncheckedIndexedAccess` and
`exactOptionalPropertyTypes` over the output. Only the TypeScript output is affected: the default JS output has no types.

### Cause

- The typed module of a pure function imports only the types of its signature. The types its text names are **copied into** the
  function: each alias or interface, and every type those name. The text must stand alone, because a package ships it to other builds.
- The copier replaces type names. What it cannot copy (a class, for example) becomes `any`, on purpose.
- It does not look at a **key in square brackets**. `{readonly [brand]: 'UserId'}` is copied as written, and `brand` is a value of the
  original module, unknown in the new one.
- So it is any such key, not only symbols. All of these fail when a pure function names the type:

```ts
declare const brand: unique symbol;
type UserId = string & {readonly [brand]: 'UserId'}; // the usual way to brand a type
const KEY = 'a';
interface ByConst {[KEY]: string}                    // Cannot find name 'KEY'
interface ByEnum {[Kind.A]: string}                  // Cannot find name 'Kind'
interface Child extends ByConst {b: number}          // through its base
const t: {[brand]?: 1; z: number} = {z: 1};          // written in the function itself
```

- Fine today: `[Symbol.iterator]` (global) and `['a']` (a literal).

### Public types with the same problem

Every exported type was put in the body of one pure function each, and the output type-checked. Types with parameters got `never`.

| Package | Fail / checked | Which |
| --- | --- | --- |
| `@mionjs/run-types`, all entries | 113 / 289 | nearly every format: `UUIDv4`, `Email`, `Integer`, `CreditCard`, `DateFuture`, the bounded Temporal types, `FormattedArray`, `FormattedObject`, `FormattedMap`, `FormattedSet`; the param types holding a pattern (`StringParams`, `PatternParam`, `UrlObjectParams`, `DomainPartParams`); `StripRunTypeMeta` |
| `@mionjs/rpc-router` | 3 | `ApiBuildVersion`, `MionRouter`, `TypedRouterFactory` |
| `@mionjs/drizzle-orm` | about 20 | `Column`, `Sql`, `AnyTable`, `InferSelectModel`, `InferInsertModel`, `NamedColumn`, `TableEntry`, and others over them |
| `@mionjs/core`, `@mionjs/rpc-client` | 0 | see Limits for 4 types of the client that fail for another reason |

### Rejected

- **Drop only that key from the copy.** The copy loses a required member, so a copied value no longer fits the real type: a pure
  function calling another one with a branded id would fail. In `C extends {[key]: infer Name} ? Name : undefined` it also removes the
  `Name` that the rest of the type uses.
- **Declare the symbol again inside the copy.** Two `unique symbol`s are two types: the real value would not fit the copy, nor the
  copy the real type.
- **Import the symbol or the type.** The text is import-free so that a package can ship it, and mion's own symbol is not exported.
  That is a new design and a public API change.
- **Export the symbol from run-types.** Fixes one name, leaves every user brand broken.
- **A new diagnostic that refuses such types.** It would refuse every format in a pure function, and the function itself is fine.

## Direction

The implementer plans the details. The rule, in one line: **a type that cannot stand alone is `any`, and a key naming a value of its
module means it cannot stand alone.** That is the copier's own rule today for classes.

- A key counts when its first name (`Kind` in `[Kind.A]`) is a value that is neither global nor declared inside the function.
- The whole declaration becomes `any`, not only the member, so it fits the real type both ways.
- **An interface whose base became `any` must become `any` too.** `interface Child extends any` is itself an error
  (`TS2840`). A base that is a class has this error today, and the same rule fixes it.
- A type written in the function itself (`const t: {[brand]?: 1; z: number}`): that `{…}` becomes `any`.
- Recursive types: the check follows bases, so it must stop at one already seen.

Tried in a throwaway build of the compiler, about 50 lines:
- all 289 types of run-types type-check, and so do the ones of rpc-router and drizzle-orm;
- every example above, and a pure function that takes a branded id and passes it to another one, type-check;
- the first example builds and runs natively with scriptc.

What else could break:
- **The function's id and its JS code do not change.** Both come from the text without types. Pin it.
- **Fewer copies are counted.** A type now `any` brings none of its own types, so a function may fall under the limit of
  `purefn-too-many-copied-types`. A `@mion-expect-error` for that code is then reported as unused (a warning). Seen once in the 289.
- The contract test over syntax kinds pins which kinds the copier answers. The `{…}` kind changes its row, in the same change.

## Tests

- **Go, the copier**: each shape above gives `any`, with the error-free text; a global symbol key and a literal key stay as written; an
  interface over a refused base, and over a class; a recursive interface; the id does not move.
- **End to end**: the strict TypeScript compile test gets a pure function with a `TF` format parameter, one with a user brand, one with
  `StringParams` in its body, and two branded functions calling each other.
- **Native**: one branded pure function in the scriptc suites, if they have a place for it. Without raising a pin for others.

## Limits

- **The value is `any` inside the function.** The function's own signature stays exact for its callers. In a strict scriptc build a branded
  parameter is reported as untyped code (`SC6107`, `SC6101`); the plain build works. The way out is a plain type:
  `(id: string): boolean`.
- An interface **declared inside** the function with such a key still fails: it has no use there, and a type alias or `{…}` works.
- A package published before the fix keeps its broken text until it is built again.
- Not this bug, left alone and reported to the owner:
  - a copied type with the name of a global replaces it: with `type Date = string` in one copied module, another copied type's `Date` is that string;
  - `RouteParamType`, `RouteParamsType`, `HeadersParamsType`, `RouteReturnType` and `ErrorOfType` of `@mionjs/rpc-client` fail with
    `TS2344` / `TS2536`: a type they build on became `any` or `unknown`, and no longer fits a limit written in the type.

## Docs

The pure functions guide (`container/website/content/02.runtypes/02.guide/09.pure-functions.md`), existing section "Copied Type Limit":
one sentence, a type with a symbol or constant key (a branded type) is `any` inside the typed module, so use a plain type there when the native build
must be strict.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every example above gives a module that type-checks under the strict settings, and the same check over all public types of run-types,
  rpc-router and drizzle-orm has no `TS2304`.
- No pure function id and no JS output changed.
- The Go suites, the strict TypeScript compile test and the scriptc suites pass, with no pin raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
