---
type: fix
spec: guidelines
size: complex
final-size: complex
status: ready
created: 2026-12-24
---

# A JSON Schema document says what it leaves out

## Size

complex: raised from small in planning. The document can say many of the lost rules in standard words, and a sweep of
the type suites found documents that refuse good values, fixed here too.
Final: complex. Go renderer, TypeScript runtime, one new diagnostic, docs, plus an Ajv comparison test.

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

## Plan: say it, else warn (approved 2026-12-25)

A sweep compared each document (read by Ajv) with the validator over the validation and format suites. Three groups:

1. **Say what can be said** (`pkg/schemadoc`), no warning needed after it:
   - enum values print (an integer value made every enum `{}`);
   - `object` count rules also print `minItems` / `maxItems`;
   - number and template keys print as `patternProperties`, closed when no string key exists; the number pattern covers
     every number a key can spell (`-1`, `1.5`, `1e+21`);
   - `closedPatterns` that match the pattern keys print `additionalProperties: false`; stacked `contains` and
     `propertyNames` print through `allOf`;
   - union arms and properties the validator skips leave the document.
2. **Warn for the rest**: one warning at the call site, `json-schema-rule-left-out`, naming where and which rule.
   Cases: key rules on `object` (its arrays), object rules on an array or tuple, collection rules on Date, URL, Temporal,
   Promise, function, Map and Set, merged object unions, padded or rest tuple slots, a closed key list that is not the
   declared one, a format with no words.
3. **Never refuse a good value**: own commits for date/time/url formats that claim a stricter standard format,
   `v: string | undefined` listed as required, `prefixItems: []` and `enum: []` (both invalid schemas).

Decisions:

- Rules kept only in mion's own keywords (Date bounds, uuid version, bigint bounds) give no warning. The guide lists them.
- The validator skips object rules on classes, arrays, Map, Set and the like. That is a validator bug with its own todo.
  Here the document only warns.
- Docs: a "What a Document Cannot Say" section in the JSON Schemas guide, and the dialect spec.

## What shipped beyond the plan

- `integer`, `length` and `ipv4` / `ipv6` have standard words, so they are printed: `type: 'integer'`,
  `minLength` + `maxLength`, `format`.
- A branded type prints its base type beside `tsMeta`, so a plain validator checks it.
- A closed document (`encoderStrategy: 'clone'`) accepts a union of objects with the keys of every member, because the
  encoder writes them all. It uses `propertyNames`, not `additionalProperties`, in a union.
- A tuple with items after its rest item prints the items before it and the smallest length, and warns.
- `jsonSchemaAgreement.test.ts` compares documents with the validator and the encoder through Ajv, and sweeps the
  samples of the validation and format suites. Ajv is a root dev dependency.
- Kept on purpose: `TF.Email` and `TF.StringUrl` still print `email` / `uri`, though both accept non-ASCII characters
  a strict `format` check may refuse. The names help tools more than the rare refusal costs. The guide says so.
