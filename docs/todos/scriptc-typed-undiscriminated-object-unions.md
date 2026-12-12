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

The owner picks one direction below.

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
