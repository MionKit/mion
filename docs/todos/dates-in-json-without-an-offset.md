---
type: fix
spec: guidelines
size: small
status: blocked
created: 2027-01-01
---

# A date text without an offset is read in the machine's time zone

## Size

`small`: one place where JSON text becomes a `Date`. Breaking for clients that send such texts.

## Order

Waits for the owner's choice. If it is built, it belongs in the one breaking release.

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

Three ways, the owner picks:

1. Read it as UTC, like the limits (recommended): the same answer on every machine, and no text is refused.
2. Refuse it: the sender must say what moment it means. Stricter, and more clients break.
3. Leave it and say so in the docs.

Whatever is picked must not slow down texts that end in `Z`: measure it.

## Docs

The dates page: what a text without an offset means.

## Done when

- The chosen answer is the same in two time zones, for parse and every JSON decoder, with a test that fails on `main`.
- The simplify-docs and simplify-comments passes ran, each as its own commit.
