---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-24
---

# A JSON Schema document says what it leaves out

## Size

small: one diagnostic from an existing list, plus the spots that add nothing to the list.

## Intent

A generated JSON Schema document can be looser than the validator, and nothing tells the user. A client that trusts the
document sends values the server refuses.

## Context

No prior discussion: found while adding the missing params on `object` and tuples.

- The document renderer keeps a list of what it could not say ("the document under-constrains"). Only its own unit tests
  read that list. The build and the runtime use the document text alone, so the user never sees a warning.
- Some losses do not even reach the list: params on a `Date`, `URL`, Temporal type, `Promise` or function.
- `object` admits arrays, and JSON Schema skips object rules on an array. The validator does not:

  ```ts
  createValidateFn<TF.FormattedObject<object, {minProperties: 1}>>()([]); // false
  // the document: {type: ['object', 'array'], minProperties: 1} accepts []
  ```

- With `fixedTuples` on, a tuple with optional or rest slots drops its collection params and only adds to the unread
  list: its wire form pads and nests items, so `maxItems` there would count wrong ones.

## Direction

- Turn the list into a build diagnostic at the call site, a warning, like the other "silently not checked" ones.
- Add an entry for each loss that has none. For `object`, first check if an array
  rule (`minItems`) can say the same.
- The implementer plans the details, code number and wording included.

## Limits

- Some rules have no JSON Schema spelling at all. They stay out of the document; the warning only says so.

## Tests

- One case per loss: the warning shows, at the right line. Both `getRunTypeId` call shapes.
- A type the document says in full gives no warning.

## Docs

"JSON Schemas" guide page, new section: what a document cannot say, and the warning.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every rule a document leaves out gives a build warning, tests above passing.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
