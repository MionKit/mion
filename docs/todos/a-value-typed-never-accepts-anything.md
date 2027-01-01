---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# A function built from a value typed `never` accepts anything

## Size

`medium`: one reading of the inferred type, and a changed message. Breaking for calls of this kind.

## Order

Best in the one breaking release.

## Intent

Same type, same result everywhere: both call shapes give the same function (owner, 2026-12-31).

## Context

Seen while building the enum values, 2027-01-01, the cause not looked into:

```ts
type Clash = {k: 0} & {k: 1}; // TypeScript reduces it to never
createValidateFn<Clash>(); // says that no value fits, and refuses every value
declare const v: Clash;
createValidateFn(v); // says "accepts all" (`validate-any-accepts-all`), and accepts every value
```

Check first if a plain `declare const v: never` does the same, and what type the call infers there.

## Direction

The value form reads the type of the argument, as the other form does. If TypeScript itself infers `unknown` there, say so
in the plan: a clear message may be all that fits. The implementer plans the details.

## Docs

None.

## Done when

- Both call shapes give the same function and the same message, for the clash and for plain `never`, or the plan says why
  not and the message names the real cause.
- The simplify-comments pass ran on every touched source file, as its own commit.
