---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5b1b: accessor values in the JSON keyed, compact, format and flat union families

## Size

`complex`: one PR in one area (`cachegen/typefunctions` and its `formats` subpackage, one recorder in the resolver),
but it touches many families (JSON keyed prepare and restore, both compact families, format transform, the flat
union files, the JSON shared loops, the class serializer wrappers, about 170 places that spell an accessor) and
changes the format interface (42 format methods and the unique key builder take a value; about 260 accessor
spellings in 22 format files, mechanical). Output stays byte for byte the same.

## Status

Part 5b1b of the `feature-generated-code-ast` umbrella, phase B; second of the five 5b1 pieces (C25). The value
design, the transition pieces (raw value, text mirror, bridge node, twin check, spelling check) and the rules are
written once in `part-5b1a-accessor-values-validate.md`: read its "The value design" and "Blockers" first.

Waits for: 5b1a (and everything 5b1a waits for). Phase B order (C25): 5a1 → 5c1a → 5c1b → 5c1c → 5b1a → 5b1b → 5b1c →
5b1d → 5b1e → 5b2 → 5a2 → 5c2 → 5e. Must not run beside any other 5b1 piece, 5c1a to 5c1c, 5b2, 5a2, 5c2, nor beside
5d (format error keys and pure fn types: it edits `formats`).

## Problem

After 5b1a, the walker, the context and the validate families hold accessor values; these families still build
accessors as strings and hand them to the walker as raw values (params from the text scan) or spell them as text,
so a tree walk cannot see what they read. Formats are the same for every family: each format check takes the
accessor as a string (`isEmail(v.a)`), so a format check under a Map key (`k0`) spells the local as text, and 5a2's
"is this local read" would say no and drop a binding that is read.

Tiny example, JSON keyed restore of `{d: Date}` today: `v.d = new Date(v.d)` is one string; after this part `v.d` is
one member value listed twice, and the printed text is the same.

## Context

### How these families build accessors today (main at `3e82a00`; parts 3 and 4 change the form of bodies only)

- **JSON keyed prepare and restore** (`json_prepare.go`, `json_restore.go`): properties via the member builder, then
  the child setter; index signatures (`v[k0]`), Map and Set entries (`e0`), tuple slots through the tuple model's
  index (a fixed position or, after a rest, `(v.length - n)`), the accessor copy for class getters
  (`v = {...v, id: v.id}`), the inherited-name read (`requiredAnyRead`), presence tests, and the leaf probe context
  (5b1a already sets it through the setter).
- **Compact families** (`json_compact.go`, `json_compact_restore.go`): wire slots by member name or position, the
  compact entry loop; the encode calls the clone primitive (`safeChildExpr`, converted in 5b1c).
- **Format transform** (`formattransform.go`): properties, array elements (`indexedElement`), tuple slots, the
  format's own transform method (`EmitFormatTransform(annotation, v, nil)`).
- **Flat unions** (`union_flat.go`, `union_flat_compact.go`, `union_flat_layout.go`): merged properties, the
  discriminator read, the tagged pair decode with its in-place unwraps (`const dec0 = v[0]; v = v[1];` and the same
  on a member, `sub0`), throw sites (`unionDecodeThrow`, `unionIndexThrow`, including the `#before:` site).
- **JSON shared loops** (`json_shared.go`): the array element loop (`i0`, `v[i0]`).
- **Class serializer wrappers** (`class_serializer.go`): the instance local (`ci0`) and member copies.
- **Accessor helpers** (`accessors.go`): the presence tests by name, the `in` test, the inherited-name read, the
  accessor copy, the own-enumerability guard. 5b1a gave value forms to the member builder and the two presence tests
  validate reaches.
- **Formats** (`typefunctions/formats`): the format interface (`EmitValidateCheck`, `EmitValidationErrorsCheck`,
  `EmitFormatTransform`; since 5c1a they return nodes) takes the accessor as a string, as do the format context's
  unique items hooks (`TypedUniqueItemsCheck`, `UniqueItemsHelperArg`), served by the unique key builder
  (`unique_key.go`), whose arrow parameters (`uk0`, `uv0`) are its own locals. Callers: validate and validation
  errors (converted in 5b1a: they pass the value's print through the bridge), parse (5b1d), format transform
  (here), the resolver's mock site check (`compiler/resolver/mock_site_checks.go`, passes `"v"`), the format error
  key scan's scratch context (unless 5d removed it), and about 75 calls in about a dozen test files. Format locals
  (`ccMode0`, `reFmt0`) are not accessors.

### Decisions that bind this part

Those listed in 5b1a. In particular: C2 / C16 (shared helpers convert with the first piece reaching them; string
forms stay as wrappers until their last caller goes); C26 (the quoted-key fix's tests stay green); the value design.

### Why the formats are here (planner's choice, flagged to the coordinator)

The C25 split did not place the format interface. It must take values before 5a2 (Map key and value checks, typed
walks) or 5a2 drops read bindings. This piece is the lightest of the five without it and holds a format caller
(format transform). Rejected: 5b1a (already the largest, it carries the infrastructure); 5b1e (typed wire plus every
deletion); leaving it to 5a2 (5a2 would grow to `complex` and the hole would live through 5b2). If the plan review
sizes this piece over `complex`, the formats stage moves whole to 5b1e.

## Blockers

1. **Throw builders are 5b1d's.** The flat union decode throws (9 sites, one with the `#before:` marker) keep calling
   the string builders through the bridge node (5b1a); 5b1d gives the builders value forms and converts these sites.
   The unwrap values themselves are built here (the decode writes them).
2. **The clone primitive is 5b1c's.** The compact encode calls `safeChildExpr` with a string; it passes the value's
   print through the bridge until 5b1c converts the primitive and this call site.
3. **The tuple index is shared** (format transform, keyed prepare and restore here; parse later; clone restore uses
   the model too). Solution: the index helper's "from the end" form (`(v.length - n)`, reads the base) is built here,
   the first piece reaching it; the string form stays for parse and clone until their pieces.
4. **Formats spell the accessor about 260 times.** Solution: each format method takes the value and lists it as a
   child wherever it writes it today (with 5c1a's node builder, a text piece split around a value child). The two
   unique items hooks take the value too; the unique key builder's own arrow parameters become local values
   (element kind, no binding the walker tracks). Readers outside the families (mock site check, scratch context,
   format tests) build an argument value `v`. Parse's call passes a raw value until 5b1d.
5. **5d edits `formats`.** Never beside it; whichever lands second rebases; a 5d test calling a format method passes
   an argument value.

None other found. Checked: no marker API change; no kind switch changes; disk caches hold rendered text only; no
docs page names accessors or the format interface.

## Design

### End state of this part

- Every family listed above builds each accessor with the value helpers and lists the value wherever it spells it:
  members, quoted members, index signature reads, Map and Set entries, tuple slots (fixed and from the end), array
  elements, merged union properties, the discriminator read, the unwraps (unwrap values), the class serializer's
  instance local, the accessor copy, the inherited-name read.
- The remaining accessor helpers have value forms; their string forms stay only while a later piece's family calls
  them.
- The format interface and the unique items hooks take a value; every format lists it as a child; the unique key
  builder's parameters are local values.
- The child setter's string form loses these families' callers (remaining: clone and parse, until 5b1c / 5b1d).
- Spelling check rows cover these families and the formats (format nodes under a converted family).

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check** on the merged main: re-count the sites, re-check what 5b1a left as wrappers and what 5d changed in
   `formats`. Fold differences into this todo.
2. **Accessor helpers and the tuple index** get value forms.
3. **JSON keyed prepare and restore, JSON shared loops, class serializer wrappers** convert.
4. **Compact families** convert (the clone primitive call goes through the bridge).
5. **Flat union files** convert (unwrap values; throws through the bridge).
6. **Format transform** converts.
7. **Formats take values:** the interface, the unique items hooks and the unique key builder; validate and
   validation errors pass their value directly (their bridge goes), parse passes a raw value; the mock site check,
   the scratch context and the format tests pass an argument value.
8. **Proof:** twin check and spelling check clean over the full Go suite; comparison tool after the final rebase.

### Sites (main at `3e82a00`; re-count after parts 3, 4, 5a1, 5c1a to 5c1c, 5b1a)

| Where | Child accessor sets | Context accessor reads | Member builds | Local allocations (some accessor locals) | Spellings (about) |
| --- | --- | --- | --- | --- | --- |
| JSON keyed prepare | 4 | 5 | 2 | 3 | 30 |
| JSON keyed restore | 3 | 2 | 1 | 4 | 45 |
| compact encode / restore | 0 | 2 / 3 | 1 / 1 | 2 / 1 | 8 / 13 |
| format transform | 4 | 2 | 1 | 2 | 13 |
| flat union files | 5 | 0 | 4 | 2 | 32 (plus 9 throw sites, 5b1d) |
| JSON shared loops | 1 | 0 | 0 | 1 | 7 |
| class serializer | 0 | 0 | 2 | 1 | 14 |
| accessor helpers | | | 2 | | 7 |
| formats (22 files) and unique key | | | 1 | 6 (unique key) | about 260 + 25 |

## Tests

- Go unit tests per family, existing expectations unchanged; new pins where a value matters: a tuple slot after a
  rest (from-the-end index), a quoted property in keyed restore (`{'a b': Date}`), a flat union tagged pair (unwrap
  value printing its base), a class getter copy.
- Formats: the existing format tests pass an argument value, expectations unchanged; one test per format family
  shape (string, numeric, datetime, structural) asserts the check lists the value it was given.
- Spelling check rows for these families and for formats under validate; seen failing on a deliberately text-spelled
  local.
- Twin check (test-only, from 5b1a) clean over the full Go suite; the C26 fix's tests pass.
- Every Go test passes; JS suites on a bootstrapped host (`pnpm test`); comparison tool `SAME` after the final rebase,
  every emit mode and target, warm equal to cold.
- No marker API change: no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/`.

## Docs

None, because generated output and user-facing behaviour stay the same, and no page describes the format interface
or accessors.

## Fuzzing

None new: output is byte-identical; the comparison tool is the oracle.

## Out of scope

- JSON clone prepare and restore, unknown keys, `CtxFnParams`, the clone primitive, the index signature read and
  tuple item cast helpers: 5b1c.
- Parse, parse unions, the throw builders (the flat union throw sites included), the read-before-unwrap value: 5b1d.
- Typed wire walks, the end of every transition piece: 5b1e.
- Error paths, local kinds driving param types: 5b2. Facts read off values: 5a2.
- The class handler module's fixed helper body (`data`, `instance`): not a walk accessor; stays as is (phase C, 7j,
  may type it).

## Limits

- The flat union throws and the compact encode's clone call still go through the bridge until 5b1d / 5b1c.
- Parse's format calls pass raw values until 5b1d.

## Done when

- The listed families and the formats build and spell accessors only through values (spelling check rows pass).
- The format interface and the unique items hooks take values; no format spells an accessor as text.
- The twin check found no disagreement; the C26 fix's tests pass.
- The comparison tool says `SAME` after the final rebase; its summary is in the PR; all Go and JS tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
