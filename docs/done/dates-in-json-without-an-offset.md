---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2027-01-01
---

# A date text without an offset is read in the machine's time zone

## Size

`small`: one place where JSON text becomes a `Date`. Breaking for clients that send such texts.

Final: `complex`, raised by the plan: it changes the value read from texts that worked before.

## Order

Part of the one breaking release.

## Intent

Same type, same result everywhere (owner, 2026-12-31).

## Context

Found while planning date limits with offsets, 2027-01-01, on `main`:

```ts
createParseFn<Date>()('2020-01-01T10:00:00'); // 15:00Z on a server in New York, 10:00Z on one in UTC
```

- This is what JavaScript's `new Date(text)` does. Parse and the JSON decoders both use it.
- mion always writes `Z`, so only other clients can send such a text.
- A limit without an offset is read as UTC, so the value and its limit disagree: `TF.Date<{min: '2020-01-01T10:00:00'}>`
  takes this text in New York and would refuse it in Tokyo.

## Direction

Three ways. Owner, 2027-01-01: **1**.

1. Read it as UTC, like the limits: the same answer on every machine, and no text is refused.
2. Refuse it: the sender must say what moment it means. Stricter, and more clients break.
3. Leave it and say so in the docs.

It must not slow down texts that end in `Z`: measure it.

## Docs

The dates page: what a text without an offset means.

## Done when

- The chosen answer is the same in two time zones, for parse and every JSON decoder, with a test that fails on `main`.
- The simplify-docs and simplify-comments passes ran, each as its own commit.

## Plan: one helper for every reader (approved 2027-01-01)

- `dateFromText` (`typefunctions/date_wire.go`) prints `new Date(v.endsWith('Z')||!reNoOffset.test(v)?v:v+'Z')`. The
  regex is hoisted once per function, and only for a type with a `Date`.
- Five readers use it: parse, typed parse, typed restore, JSON restore and compact restore.
- It covers an ISO date with a time and no offset, with `T`, a small `t` or a space. Node, Bun and the native build read
  each of them with a `Z` as the right moment. Texts such as `Jan 1 2020` still follow the machine, and the docs say so.
- `endsWith` comes first, so the text `toJSON` writes never runs the regex: about 2 ms on 208 ms per million dates
  (one local run, Node 26, median of 15).
- Every reader has checked for a string before, so a value that is no text gives the same result as before.
- Disk cache version 75.
