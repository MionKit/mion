---
type: feature
spec: guidelines
status: parked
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

- Discriminated unions and unions with at most one object member: already typed.
