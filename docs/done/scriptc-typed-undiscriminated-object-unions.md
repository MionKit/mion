---
type: feature
spec: guidelines
status: done
created: 2026-12-12
size: complex
final-size: complex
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

**Decided (owner, 2026-12-14): a union carries an index only where two members write the same wire.** This runs
next, right after the wire types PR merges and before the rest of the scriptc work (strict suites, benchmarks,
gotchas audit), so that work types and measures the final wire. The parked note above is history.

- The `[index, value]` tuple exists for one reason: two different members write the same wire type, so the value
  alone can not say which member to decode. `Date | string` is the case: both write a string, and a plain string
  can read as an ISO date. Only there the index stays.
- Everywhere else values are written as is and object members are flattened into one object (today's merge).
  `prepareForJson` adds no index or tuple; `restoreFromJson` and parse pick the member from the value (its JSON kind,
  a discriminant prop value), never from an index. This drops the tuple from `Date | number`, `Date | null`,
  `bigint | null`, each item of `(Date | number)[]`, and the `[-1, …]` around merged objects when no other member
  writes an object. The tuple was added for serialization only: validation never reads it.
- The plan settles, starting from today's code: which members carry the index when only some collide
  (`Date | string | number`), how an index tuple is told apart from a member that writes an array (an array, a tuple,
  a Map's entries, a Set), and an object member next to a record.
- Test colliding unions in every position (owner, 2026-12-14): a `Date | string` member at the root, as a prop and an
  optional prop, in array items, in tuple slots, as record and Map values, a Map key, in a Set, inside an object union
  and inside a recursive type. Each one holds both a Date and a plain string that reads as an ISO date
  (`'1970-01-01T00:00:00.000Z'`), and each round trip gives back the same member. Same for the other collisions the
  plan finds (`bigint | string`, `URL | string`, …). Rows in the wire types suites, so tsc, the strict scriptc build
  and the pinned JSON text all check them.
- Discriminated unions: print per-member wire types with the same JSON, `{kind: 'circle'; r: number} |
  {kind: 'square'; side: string}` for clone and `['circle', number, 0] | ['square', null, string]` for compact, in
  place of the merged `{kind: 'circle' | 'square'; r?: number; side?: string}`. `JSONShape<T>` follows `W_`.
- Undiscriminated object unions: options B and C below, weighed against the rule above.
- Known gap to settle here: a union like `{a: unknown; k: string} | {b: string}` decodes `{"k":"x"}` as `{k: 'x'}`,
  with no `a` key, while a plain object writes `a: undefined` back. The union decoders are a pass-through for this
  shape; the wire types suites pin today's result.
- Order: the plan lists every union shape with its wire before and after. Then implement in the node order the wire
  types work used, each group green before the next and its own commits, in one PR: atomic, arrays, interfaces,
  recursive, unions, others. Within a group, atomic members before the `[-1, …]` around object members.
- Performance: run the repo benchmarks before and after. Quick check (2026-12-14, Node micro-benchmark,
  `(Date | number)[]` of 1000 items, hand-written to mirror the generated code): encode 597 → 540 µs (Date `toJSON`
  dominates), decode 391 → 191 µs, parse 393 → 209 µs, JSON 19.4 → 15.4 KB.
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

## Plan: the discriminator only where two members collide (approved 2026-12-14)

- Rule, beside `wireShapeOf` in `wire_model.go`: `jsonKindsOf(member, form)` maps the wire shape to the JSON kinds it
  can write (wireText → string, items / entries / tuple → array, object → object or array when positional,
  absent → null, any value → every kind, a union → its members' kinds, or array only when it tags them, a named user class
  → every kind but null). `decodeClassOf(member, form)`: `raw` when the JSON is the value, else the text subkind
  (date, url, temporal, bigint), `undefined`, `merged` for all mergeable object members, or the member itself.
- `needsDiscriminator(arms)`, one answer per union (owner, 2026-12-15): two members share a JSON kind with different
  decode classes. Then every member carries the index, the bare-kind one too (`string | Date` writes `[0, "x"]`), so a
  plain value never reads as a pair. The same rule over a merged prop's candidates; with a discriminant no candidate
  carries it.
- Encoders write `[index, value]` for every member of such a union; decoders pick a bare member by its JSON kind, a
  tagged one by its index, a discriminated object member by its discriminant (member by member, so a required
  `unknown` key comes back). An undiscriminated object union keeps the merged restore, so `{a: unknown; k: string} | {b: string}` still
  decodes `{"k":"x"}` without an `a` key: no member is known without trying each.
- A named user class carries it next to anything but null: a registration the build can't see may write any kind.
- W_ / C_, `JSONShape`, the JSON Schema document and every decoder family read the same rule. `JSONShape` is wider
  than W_ only where a type can't tell, each case listed with its reason.
- Tests: `Date | string` in every position with a Date and an ISO-looking string, the other collisions, an oracle that
  computes the rule from each member's own encoder over a list of unions (clone, mutate and compact), and a colliding-union fuzz flavour in
  the roundtrip lane.
- Order: shared rule, then atomic, arrays, interfaces, recursive, unions, others; one PR, `!` commits for the wire.

## Size

As sized: a per-member flag for the client was tried and dropped for the per-union rule (owner, 2026-12-15).
