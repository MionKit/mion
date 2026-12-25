---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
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

- Every rule a document leaves out gives a build warning, tests above passing. Rules kept in mion's own keywords are the
  exception: the guide lists them.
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
   - union arms the validator skips leave the document, and a property it skips checks nothing (a symbol, function or
     Promise property keeps its annotation).
2. **Warn for the rest**: one warning at the call site, `json-schema-rule-left-out`, naming where and which rule.
   Cases: key rules on `object` (its arrays), object rules on an array, tuple, Date, URL, Temporal, Map or Set,
   collection rules on an object, merged object unions, padded or rest tuple slots, checks over values sent as pairs, a
   type with no JSON form, a format with no words. A closed key list that is not the declared one prints as
   `propertyNames`.
3. **Never refuse a good value**: own commits for date/time/url formats that claim a stricter standard format,
   `v: string | undefined` listed as required, `prefixItems: []` and `enum: []` (both invalid schemas).

Decisions:

- Rules kept only in mion's own keywords (Date bounds, uuid version, bigint bounds) give no warning. The guide lists them.
- The validator skips object rules on classes, arrays, Map, Set and the like. That is a validator bug, fixed on its own.
  Here the document prints the rule on a class and warns on the others.
- Docs: three sections in the JSON Schemas guide (rules left out, rules a standard validator skips, values a strict one
  refuses), and the dialect spec.

## What shipped beyond the plan

- Object rules are now checked on arrays and tuples, and refused at build time on a `Map`, `Set`, `Date`, `URL` or
  Temporal type, as a collection rule is on an object. So the document has no warning for a refused rule, and prints
  `minProperties` / `maxProperties` of an array or tuple as `minItems` / `maxItems`: their keys are their indexes.

- More rules have standard words, so they are printed: `integer` as `type: 'integer'`, `length` as `minLength` +
  `maxLength`, and the formats `ipv4`, `ipv6`, `regex`, `idn-email`, `idn-hostname`. A `multipleOf` with a
  `multipleOfTolerance` leaves its keyword out.
- `email`, `hostname` and `uri` are printed only for mion's own patterns, never for a custom one.
- A branded type prints its base type beside `tsMeta`, so a plain validator checks it.
- A closed document (`encoderStrategy: 'clone'`) accepts a union of objects with the keys of every member, because the
  encoder writes them all. A member that lacks some of those keys lists them in `propertyNames`, one that has them all
  gets `additionalProperties: false`, and one beside a member that keeps every key stays open. Schemas that check the same
  value (`contains`, `allOf`, `patternProperties`) stay open too.
- A tuple with items after its rest item prints the items before it and the smallest length, and warns.
- Default tuples: an optional item also accepts `null`, which the encoder writes for a missing one before another item.
- A `Set` asks for unique items only when it holds primitives: two equal objects are two items of a `Set`.
- `jsonSchemaAgreement.test.ts` compares documents with the validator and the encoder through Ajv, and sweeps the
  samples of the validation and format suites. `jsonSchemaTupleAgreement.test.ts` does it for tuples in both tuple modes.
  Ajv is a root dev dependency.
- Kept on purpose, each a little stricter than the type, and listed in the guide:
  - `TF.Email` and `TF.StringUrl` still print `email` / `uri`, though both accept a few values a strict `format` check
    refuses (`ñ@example.com`, `https://example.com/{id}`). The names help tools more than the rare refusal costs.
  - A fractional `multipleOf`, which mion checks with a tolerance and a standard validator may not.
  - In a union sent as pairs, an undeclared key named like another member's property must hold that property's type.
