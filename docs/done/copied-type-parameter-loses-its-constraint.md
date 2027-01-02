---
type: fix
spec: guidelines
size: small
final-size: medium
status: done
created: 2026-12-27
---

# A copied type whose parameter loses its constraint does not compile

## Size

`small`: one more case for the existing rule that types an uncopyable type as `any`, plus tests.

Final size: `medium`. Finding the uses that need the lost limit is a file of its own, not one more case.

## Order

After the breaking release (owner, 2026-12-31). Build the two todos on copied types in a pure function's module
together: same code.

## Intent

**Low priority: this is rare.** A TypeScript build (`emitMode: 'ts'`) copies the types a pure function names into its
generated module. Some valid types produce a copy that does not compile. The generated module should always compile.

## Context

Found with rpc-client's `ErrorOfType`, the only type `@mionjs/client` exports that still fails. Reproduced on `main`,
2026-12-27:

```ts
export const check = registerPureFn((): boolean => {
  const error = 0 as unknown as ErrorOfType<RpcError<'a'>, 'a'>;
  return Boolean(error);
});

// generated module
type AnyRpcError = any;
type ErrorOfType<E extends AnyRpcError, T extends E['type']> = E extends any ? (T extends E['type'] ? E : never) : never;
// error TS2536: Type '"type"' cannot be used to index type 'E'.  (twice)
```

Cause: `AnyRpcError` is built on the `RpcError` class. A class cannot be copied, so it becomes `any`. TypeScript treats
`E extends any` as no constraint at all, so `E['type']` is refused.

It is one case of a wider class. Any type parameter whose constraint cannot be copied loses it, and two uses of that
parameter then fail:

```ts
export class Failure {type = 'x'}

export type KindOf<E extends Failure> = E['type'];
// copy: type KindOf<E extends any> = E['type'];       error TS2536: '"type"' cannot be used to index type 'E'

type NeedsType<E extends {type: string}> = E;
export type Passes<E extends Failure> = NeedsType<E>;
// copy: type Passes<E extends any> = NeedsType<E>;    error TS2344: 'E' does not satisfy the constraint
```

A branded text type fails the same way: `type LengthOf<E extends UserId> = E['length']`, with
`UserId = string & {[brand]: …}`. A parameter used neither way still compiles, for example
`type Mapped<E extends Failure> = {[K in keyof E]: E[K]}`.

The other client types that take a route (`RouteParamType`, `RouteParamsType`, `HeadersParamsType`,
`RouteReturnType`) compile. Naming one still stops the build with `purefn-too-many-copied-types`, since each brings
about 70 types along. That is the documented limit, not this bug.

Options:

1. **Type the whole copied type as `any` (recommended)** when a parameter lost its constraint and the type indexes that
   parameter or passes it to another constrained parameter. This is how other uncopyable types already behave. Little
   is lost: the argument is usually the same uncopyable class, so it is `any` already.
2. **Write a loose constraint**, `E extends {[key: string]: any}`. Fixes `E['type']`, but not `NeedsType<E>`, and it
   refuses text arguments such as a branded string.
3. **`any` for every type with a lost constraint.** Simplest, but types that compile today, like `Mapped`, would lose
   their shape.
4. **Leave it and document it.** Fair given how rare it is. A user can name a plain type instead.

Owner, 2026-12-31: option 1.

## Direction

Option 1. The implementer plans the details. A fix must keep every type that compiles today exactly as it is written
now, and must count a type that becomes `any` as not copied.

## Limits

The affected types are `any` inside the generated module. Callers still see the type the author wrote.

Rare forms still do not compile, and a plain type instead of the class is the way out:

- The pure function's own type parameter: `<E extends Failure>(value: E) => value.type`.
- A lost limit inside a larger type: `(E & {a: 1})['type']`.
- Any other use the plan's table does not list: when unsure, the copy is kept.

## Docs

`container/website/content/02.runtypes/02.guide/09.pure-functions.md`, existing section "Copied Type Limit": its tip
lists which types are `any` in the typed module. Add this case only if it fits in a few words.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- `ErrorOfType`, `KindOf`, `Passes` and `LengthOf` above generate a module that typechecks.
- A test pins that `Mapped` keeps its written form.
- The Go and compile suites pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: refuse the copy and write again (approved 2027-01-02)

Uses the "write again" rounds that reserve names, from the same PR: a copy that no longer compiles is noted as
refused, and the next round writes `any` for it, as for any type that cannot be copied.

A copy is refused when a type parameter lost the limits it had (its constraint, or the X of an enclosing
`E extends X ? …`) and one of these uses needs them:

| Use                                                          | Example                                     |
| ------------------------------------------------------------ | ------------------------------------------- |
| Read by a fixed key, or used as the key                      | `E['type']`, `Dict[E]`                      |
| Passed to a parameter with a limit, or whose keys are picked | `NeedsType<E>`, `Pick<E, 'type'>`           |
| Used as keys, in a text type, spread, or as a rest parameter | `{[K in E]: 1}`, `` `x-${E}` ``, `[...E]`   |

It is refused too when it reads the `U` of a `Box<infer U>` whose class became `any`.

When unsure the copy is kept, so a type that compiles today never becomes `any`. A test lists 23 kept and 31 refused
types. Each refused one was built with `main` first, and TypeScript refused its copy there. All 578 types that run-
types, router, core, client and drizzle-orm export were built before and after: only `ErrorOfType` became `any`, the
one that did not compile.

- **It ends.** Types refused only grow. Names are reserved once no more types are refused, and then only grow. One test
  needs several rounds and both kinds of note.

Changed: `pkg/cachegen/purefunctions/lostlimit.go` (new) and `typedtext.go`.
