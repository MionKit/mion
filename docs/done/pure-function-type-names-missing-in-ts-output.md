---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-26
---

# A pure function whose type has a symbol key breaks the TypeScript output

## Size

`small`: one rule in the Go part that copies types into a pure function's module, and its tests. Nothing new for users.

Final: as sized. One addition, a type parameter left unused by the rule is written `_Name`.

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
- It did not look at a **key in square brackets**. `{readonly [brand]: 'UserId'}` is copied as written, and `brand` is a value of the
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
| `@mionjs/router` | 3 | `ApiBuildVersion`, `MionRouter`, `TypedRouterFactory` |
| `@mionjs/drizzle-orm` | about 20 | `Column`, `Sql`, `AnyTable`, `InferSelectModel`, `InferInsertModel`, `NamedColumn`, `TableEntry`, and others over them |
| `@mionjs/core`, `@mionjs/client` | 0 | see Limits for the types of the client that fail for another reason |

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

### Measured

Every exported type in the body of one pure function each, types with parameters given `never`:

| Package | Failed before | Fail now | Checked |
| --- | --- | --- | --- |
| `@mionjs/run-types` | 113 | 0 | 289 |
| `@mionjs/router` | 3 | 0 | 85 |
| `@mionjs/drizzle-orm` | 26 | 0 | 55 |
| `@mionjs/core` | 0 | 0 | 79 |
| `@mionjs/client` | 1 | 1 (`ErrorOfType`, `TS2536`) | 54 |

The other client types named in Limits do not fail here: that depends on the types given to them.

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
- An interface declared inside the function that **extends** such a type still fails. `interface L extends ByConst {z: number}` gave
  `TS2304: Cannot find name 'KEY'`, and now gives `TS2840: An interface cannot extend a primitive type like 'any'`.
- `infer` from such a key, in a type **written inside** the function, still fails. `type N<C> = C extends {[brand]: infer I} ? I : 0` gave
  `TS2304: Cannot find name 'brand'`, and now gives `TS2304: Cannot find name 'I'`. The same type written outside the function works.
- An interface over an **alias** of such a type (`type Alias = Plain & ByConst; interface Over extends Alias {d: number}`) is copied, over
  an alias that is `any`. It compiles, but `noPropertyAccessFromIndexSignature` reports `over.b` (`TS4111`). A class behind an alias
  already did this.
- A type parameter that only an `any` reads keeps its name in three places: on a type written in the function (`type L<T> = NameOf<T>`),
  written inside a copied type (`infer X`, `<X>(value: Box<X>) => void`), and on an interface declared more than once.
  Only `noUnusedLocals` / `noUnusedParameters` report it (`TS6133`).
- A package published before the fix keeps its broken text until it is built again.
- Not this bug, left alone and reported to the owner:
  - a copied type with the name of a global replaces it: with `type Date = string` in one copied module, another copied type's `Date` is that string;
  - `RouteParamType`, `RouteParamsType`, `HeadersParamsType`, `RouteReturnType` and `ErrorOfType` of `@mionjs/client` fail with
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

## Plan: the copier's rule reaches keys and bases (approved 2026-12-26)

All in the Go file that copies types into a pure function's module, on the syntax tree:

1. A key counts when its first name is a value neither global nor declared inside the function.
2. Copy or `any` is decided in one place. A type is `any` when one of its declarations holds such a key at any depth, or is an
   interface with a base that is `any` (another such type, a class, a namespace member). A set of seen types ends a cycle of bases.
   This comes before the type takes a name or brings its own types.
3. A `{…}` written in the function with such a key among its own members is `any`, and only that `{…}`:
   `{o: {[KEY]?: 1}[]}` gives `{o: any[]}`.

4. A type parameter of a copied type that nothing left in the copy reads is written `_Name`, with one more `_` while that name is taken.
   Without it nearly every format fails under `noUnusedParameters`, since `Name` and `Params` were read only by the type now `any`.
   It covers a class too (`type A<T> = Box<T>`), and a parameter the author never read. Added during the build.

No disk cache version change: the cache holds type functions only, and names a pure function by its id, which does not move.
No fuzz test: the set of shapes is small and closed, and the check over all public types covers more real ones.
