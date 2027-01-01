---
type: fix
spec: guidelines
size: complex
status: done
created: 2027-01-01
final-size: small
---

# A function built from a value typed `never` accepts anything

## Size

`complex`: first sized `medium`, as one reading of the inferred type and a changed message. Raised because it is breaking.
Final: small, one condition in the scan.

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

## Plan: a value typed as a clash (approved 2027-01-01)

TypeScript infers `unknown` for the type argument when the value is `never`. The scan then reads the type of the value
itself. It did so for plain `never` already, which was right on `main`, but not for a clash, which TypeScript also reduces
to `never`. Both now take the same path, so both call shapes give the same id, function and message. `Clash | string` is
plain `string`, with no message. Tests: `TestNoValue_ValueAlone`, and "a value typed as a clash" in `neverMember.test.ts`.
