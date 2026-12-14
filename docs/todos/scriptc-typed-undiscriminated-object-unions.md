---
type: feature
spec: guidelines
status: ready
created: 2026-12-12
---

# scriptc: typed JSON functions for object unions without a discriminant

## Why

Under `target: 'scriptc'` a union with two or more object members and no discriminant (a required field every
object member declares with a different literal value) keeps untyped JSON functions: the encoder, decoder and
parser run on scriptc's dynamic tier, and the build warns `scriptc-union-not-discriminated` at the marker site.

`type Shape = {r: number; at: Date} | {side: number; at: Date}` is the shape. Its JSON form merges the object members
into one record, `[-1, {r?: number; side?: number; at: string}]`, so nothing on the wire says which member a value
came from, and no single member type describes the record. A discriminated union reads each member through its own
type after its discriminant matches; that is what makes it static.

**Parked (2026-12-14): existing behaviour stays.** The merged `[-1, mergedObject]` wire is intentional:
`ts-go-runtypes/pkg/cachegen/typefunctions/union_flat.go` (header comment) merges object members so encode never runs
a per-object `validate` walk to pick a member. Options B and C both bring that walk back (B on encode and decode, C on
encode), so neither fits the existing design. Under `target: 'scriptc'` these unions keep running on the dynamic tier
with the `scriptc-union-not-discriminated` warning (`reportUndiscriminatedScriptcUnion`, `union_flat_layout.go`); the
scriptc guide lists it as a limit (`scriptc-gotchas-audit.md`). The text below is kept as history.

**To review (owner, 2026-12-14): is the union envelope still needed?** Reopened (owner, 2026-12-14): this review
runs next, right after the wire types PR merges and before the rest of the scriptc work (strict suites, benchmarks,
gotchas audit), so that work types and measures the final wire. The parked note above is history. At first the
encoder put the member index in the wire, `[memberIndex, value]`, and the decoder read it to pick the member. Object
members are now merged into one record, and a discriminated union picks its member on decode by its discriminant,
so the `[-1, merged]` tuple around the object may no longer earn its place. Investigate, on every target, with
today's code as the starting point:

- Object members: drop the `[-1, …]` envelope where the JSON kind alone tells the object apart from the other members
  (a JSON object next to string / number / boolean / null / array members), and write the merged object itself. Same
  question for `{…} | null`, where compact already writes null raw and clone writes `[0, null] | [-1, {…}]`.
- Atomic members: keep `[memberIndex, value]` only where two members share a JSON kind (`Date | string`: both
  strings). `Date | null` and `bigint | null` write `[1, "…"]` / `[0, null]` today although JSON already tells null
  from a string; `string | null` is raw.
- Discriminated unions: print per-member wire types with the same JSON, `{kind: 'circle'; r: number} |
  {kind: 'square'; side: string}` for clone and `['circle', number, 0] | ['square', null, string]` for compact, in
  place of the merged `{kind: 'circle' | 'square'; r?: number; side?: string}`. `JSONShape<T>` follows `W_`.
- Undiscriminated unions: options B and C below, weighed against the answer to the first point.
- Owner direction (2026-12-14): serialize every value as is, and for a union flatten all object members into one
  serializable object (today's merge). The `[index, value]` tuple was added for serialization only (validation never
  reads it) and is not needed for atomic values: remove it wherever it is not strictly required. It is costly: an
  array of a union pays one tuple per item, `(Date | number)[]` writes `([0, number] | [1, string])[]`.
- Keep an index only for the exotic cases where the JSON value alone can not say which member to decode: members
  that write the same JSON kind and need different decodes (`Date | string`, `bigint | string`, `Date | bigint`,
  `URL | string`, a class member next to a string). List each one kept and why.
- Order: investigate first (each union shape, keep or drop its index, with the reason). Then implement in the
  node order the wire types work used, each group green before the next and its own commits, in one PR: atomic,
  arrays, interfaces, recursive, unions, others. Within a group, atomic members before the `[-1, …]` around object
  members. Run the benchmarks before and after.
- Owner direction (2026-12-14): decoding decides from the values alone, never from an index. `prepareForJson`
  drops the logic that adds indexes and tuples; `restoreFromJson` and parse pick the member from the value (its JSON
  kind, a discriminant prop value), not from a tuple index. Where values alone can not decide (`Date | string`: a
  string that reads as an ISO date), list the case and bring it back to the owner before choosing (keep an index,
  first-match by value, or a compile warning).
- Quick check (2026-12-14, Node micro-benchmark, `(Date | number)[]` of 1000 items, hand-written to mirror the
  generated code): encode 597 → 540 µs (Date `toJSON` dominates), decode 391 → 191 µs, parse 393 → 209 µs, JSON
  19.4 → 15.4 KB. A real run of the repo benchmarks replaces these numbers.
- Known gap to settle here: a union like `{a: unknown; k: string} | {b: string}` decodes `{"k":"x"}` as `{k: 'x'}`,
  with no `a` key, while a plain object writes `a: undefined` back. The union decoders are a pass-through for this
  shape; the wire types suites pin today's result.
- Check scriptc early: without the index the typed decoder dispatches on the JSON value's kind (`typeof`,
  `Array.isArray`, null), where scriptc has known bugs (`scriptc_workarounds.json`: typeof-cast-read-several-arms,
  record-union-literal-as-unknown, date-from-narrowed-union). Parse already dispatches a raw union by wire shape
  (`parse_union_group.go`): reuse that.
- Any change to the written JSON is a breaking wire change (`!` commit, release note), the same on every target.
  Each union row in the wire types suites (`packages/run-types/test/features/wireTypes*.rows.ts`) pins its JSON text,
  so the change shows there.

Owner decision (2026-12-13): **option C**, the wire names the member, on every target. Option B is kept below only
as the rejected alternative.

Owner (2026-12-14): the decision stands. Before building, check how today's code already handles this and reuse it;
keep the change minimal, no other new behaviour.

### Decided for option C

- Applies to undiscriminated unions with two or more object members, on every target (the wire must not depend on
  the target). Plain JS output changes for these unions; that is the point of the change.
- The encoder picks the first member in declaration order whose typed check passes, once, at encode time. The member
  is chosen statically where it can be (a value's own class, a literal field), and by ordered checks only where it
  can't.
- Breaking wire change: `feat(...)!` commit with a `BREAKING CHANGE:` footer (git-cliff writes the CHANGELOG), and a
  line in the release notes. JSON written by an older build is not read; no compatibility path.
- Update the wire model (`typefunctions/wire_model.go`), the W_ printer, the wire-shape corpus and every decoder
  family, so the check that W_ matches the produced wire keeps passing.

## Option B: ordered per-member typed check, same wire

Keep the merged wire. Encode: test the members in declaration order with each member's typed validator, encode
the first that passes through its own type. Decode / parse: try each member's typed decode against the merged record
in order, first success wins.

- Behaviour: a value matching two members (`{r: 1, side: 2, at}` matches both when extra keys are allowed) now
  encodes as the FIRST member only, so the second member's keys are dropped where the merged clone kept every
  declared key of every member. Decode picks the first member whose required fields are present, which can differ
  from today's merged result for overlapping members. Needs a parity check against the plain JS output, which must
  not change (scriptc-only body).
- Cost: one validator call per tried member on encode, one trial decode per tried member on decode. A union of N
  object members pays up to N checks where the merged clone pays one pass.
- Typed decode needs the member's required props read from the merged record with a TS-only `!`, as the
  discriminated arms already do.

## Option C: a wire change that names the member

Send the member index the way atomic members already do (`[memberIndex, value]` instead of `[-1, merged]`).
Every member then encodes and decodes through its own type with no trial, on every target.

- Behaviour: a breaking wire change for these unions on every target, not only scriptc: JSON written by an older
  build no longer decodes, and the encoder must still pick a member (same first-match question as option B, once,
  at encode time).
- Cost: cheapest at run time; needs a wire-format version note in `CHANGELOG.md` and the release notes.

## Out of scope

- Typed JSON functions for discriminated unions and unions with at most one object member: already typed. Their wire
  and wire types are in the review above.
