---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2027-01-01
---

# A format inside a template loses its rules with no message

## Size

`medium`: one build error, through both call shapes.

Final: `complex`, raised by the plan: it stops builds that passed before, and crosses Go and TypeScript.

## Order

Part of the one breaking release.

## Intent

What mion cannot honour is a build error, never silently ignored (owner, 2026-12-31).

## Context

Found while planning the text types work, 2027-01-01:

```ts
createValidateFn<`x-${TF.Email}`>()('x-zz'); // true: the email rule is gone
createValidateFn<`x-${TF.Int8}`>()('x-999'); // true: the limits are gone
createValidateFn<`x-${string & {a: string}}`>(); // builds, but no value is both a text and an object
```

- mion keeps only the base of the placeholder: any text, or any number.
- A plain brand (`string & {__brand: 'x'}`) has no rule to lose, so it stays fine.
- The third line is a build error everywhere else since the object joins work.

## Direction

| option                                      | for                            | against                               |
| ------------------------------------------- | ------------------------------ | ------------------------------------- |
| a. A build error for a format with rules    | small, no rule lost in silence | stops builds that pass today          |
| b. Check the format on its part of the text | the type is followed fully     | two free parts make the split unclear |

Owner, 2027-01-01: **a**. The third line is a build error too.

## Docs

The string formats page, one line, and the generated diagnostics page.

## Done when

- Each example is a build error that names the format or the object, through both call shapes.
- A plain brand in a template builds.
- The simplify passes ran on every touched page and source file, each committed on its own.

## Plan: one build error for a part of a text (approved 2027-01-01)

- `RefusedText` (`typeid/joined_object.go`) asks each placeholder of a template, and the inside of a case type, for a
  format with a rule or an object that is no brand. It reuses the brand question of the object joins.
- Both walks ask it: the id walk in `dispatch`, the node walk in `projectType`. The refusal sits in the format of the
  node, so the call site reports it as `format-invalid-params`, or as the join error for an object.
- A format has a rule when it has params, or is a named one. `TF.String`, `TF.Number` and `TF.BigInt` alone have none.
  A user's own format has none that mion reads.
- `Uppercase<TF.Email>` is refused the same way.
- The message names the family of the format: `TF.Int8` reads `TF.Number`, as in every other message.

Found while building: the builder form `RT.templateLiteral(['x-', TF.email()])` lost the format in TypeScript, in a type
helper named `Unbrand`. Bare `TF.string()` has no format to strip any more, so the helper is gone.

The error also stops what lost nothing visible: calls that check nothing (`getRunTypeId`, an encoder), a literal that fits
its format, and a format whose only params are mock samples or a transform.
