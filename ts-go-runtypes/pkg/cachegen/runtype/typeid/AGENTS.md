# typeid: platform classes, `URL`, readonly

Read before changing what counts as data or what enters a structural type id.

## A class the platform declares is not data

- Decided by where it is declared: `typeid.NotDataBuiltinOf` ([libglobal.go](libglobal.go)).
- Interface or class with ≥1 declaration in the platform = not data.
- A declaration merged into it changes nothing, whatever it adds: a patched built-in is the plain one, same id and code.
  Data members a project patches in are a warning (`PatchedBuiltins`, [patched_builtin.go](patched_builtin.go)).
- Except an interface with no runtime value (`NodeJS.ProcessEnv`): it is made to be filled, so with members
  of the project it is the project's type (`isFilledByProject`).
- No name list, ever. No folder test.

### The platform = bundled lib + environment the project loads

- Environment = `program.EnvironmentFile` ([environment.go](../../../compiler/program/environment.go)):
  - what the tsconfig `types` list resolves to;
  - what any `/// <reference types>` resolves to, a dependency's included (`@types/express` loads `node`);
  - every file those pull in through `/// <reference>`.
- Imports are never followed.
- Inside the environment only a script file or a `declare global` block counts.
  → a class a loaded package exports from a module stays data.
- Built once per Program, handed to the cache with `Cache.SetEnvironment` on every program swap.

### Settled limits, not bugs

- Ambient `declare module "x"` class in a loaded package counts (`EventEmitter` from `@types/node` needs it).
- `types: ["*"]` loads every `@types` package → their globals count.
- No `types` list (or no tsconfig) → environment = only what a `/// <reference types>` loads (also all tsgo loads).
  - No fallback. A name nothing loads becomes a silent `any` the build reports (`marker-any-from-unresolved-name`).
- A library the code imports never counts, even under `node_modules`.
- `platform_declared_test.go` pins each one, with mutation-proof pairs for both call shapes.
- `program/environment_test.go` runs on real files: the only place the compiler flags a dependency as external library.

## `URL` is a supported native, not a platform class

- `typeid.IsNativeUrl` ([nativeurl.go](nativeurl.go)) runs before `NotDataBuiltinOf`.
- Accepts the global `URL` (lib.dom, `@types/node`) and the one module `node:url` / `url` exports.
  A package's own exported `URL` is that package's class.
- Same rule for a merge: a patched `URL`, even in a `.ts` file, stays native.

## A built-in is the global one, never a name

- Known by name → ask `IsGlobalBuiltIn` ([nativecollection.go](nativecollection.go)): the global symbol of that name,
  declared in a `.d.ts`. An own or package type of that name follows its members. Never compare a name alone.
- `Temporal.X` = the global namespace, or a polyfill's type tagged `[Symbol.toStringTag]: 'Temporal.X'`
  (`isTemporalPolyfill`).
- "Does a TypeScript lib declare this member?" → `DeclaredInLib` ([libglobal.go](libglobal.go)):
  the compiler answers, so a replaced lib counts. Never a file name.

## A built-in joined with an object is a brand or a build error

- Same rule as `string & {...}` ([joined_object.go](joined_object.go)): `Date & {__brand: 'Due'}` keeps the `Date`, the
  brand goes to `TypeMeta` and the id, no function checks it.
- Any other object joined with a built-in, a list or a tuple = `RefusedJoin`, which the resolver reports.
- `extends` is the same rule: `interface Day extends Date {__brand: 'Day'}` is read as the `&` join, same id
  ([extended_builtin.go](extended_builtin.go)). One that adds nothing is the bare built-in.
- A class that extends a built-in is a build error unless both `serialize` and `deserialize` are registered for it
  (resolver's [joined_objects.go](../../../compiler/resolver/joined_objects.go)). Its own members are never walked.
- `Error & {...}` and `Blob & {...}` are read by their members. A row each in `joined_objects_test.go` pins it.

## A mapped type that copies a built-in whole is the built-in

- `Readonly<Date>`, a deep readonly, `Pick<Date, keyof Date>` → `Date`; `Readonly<Headers>` → not data
  ([copied_builtin.go](copied_builtin.go)). One rule for every built-in, asked by `Readable` before any test for one.
- The members decide, never the name `Readonly`: every public key, no other key, the same type or a copy of it under each.
- `Partial` of a built-in that is data = `refusedCopy`, reported like a refused join. Of one that is not data = the built-in.
- Each layer of a mapped type is read once (`readMapped`): twice would double the time with each `Omit<…>`.
- New built-in that is data → a row in `copied_builtin_test.go`, which fails without one.

## `DataOnly<T>` keeps platform class shapes

- `DataOnly<T>` cannot see where a class was declared → keeps their shape. Settled limit.
- Go is the one source of truth. Never add a generated or fixed list to the TypeScript side.

## One type gets one id

- "Are these two types one type?" → `EqualTypes` ([equaltypes.go](equaltypes.go)), on the id side and in the projection.
  Never compare two `Compute` texts or two node ids: inside a cycle the answer would follow the walk order.
- A copy of a self-referencing type gets the original's id, also when only part of it is copied (`copiedResults` in
  [canonicalize.go](canonicalize.go)): `interface B {n: B; m: A}` is `interface A {n: A; m: A}`.
- A walk past its first pass embeds a finished cycle as a slot, not as text: text cannot be compared again.
- A new thing a tuple merge can give → `mergeOutline` too, or two equal types are told apart too early.
- A type the walk needs (an optional child, a merged slot) comes from the checker ([checker_shim.go](checker_shim.go)),
  never an id or a node put together by hand: those miss the override and the cycle step of the written type.

## Readonly is part of the type id, though no type function reads it

- `readonly` on a property, index signature, tuple or array changes no generated code.
- Yet it is in the structural id (`readonlyBit` in [typeid.go](typeid.go)) and in reflection.
- Why: equal ids share ONE node. A flag left out of the id → reflection, the `jsonSchema` doc's `tsReadonly`
  and `mion convert` report whichever twin was projected first.
- `ReadonlyMap` / `ReadonlySet` = the Map / Set kind + `readonly`.
- New readonly position → projection + id together, through one shared predicate (`typeid.IsReadonlyCollection`).

## The id text is a JSON format

- A union's members are numbered in the JSON by the order of their id texts (`sortMembers` in
  [union_order.go](../union_order.go)). Respelling any id, or adding a salt to a digest, can renumber stored JSON and
  breaks older clients. `TestUnionOrder_Pinned` notices. On purpose → a breaking change: `!` commit, release note.
- Only the short hash made from the text may hold the mion version.
