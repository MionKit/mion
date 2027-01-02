---
type: chore
spec: guidelines
size: small
status: ready
created: 2027-01-02
---

# The client ships the params parse function and never calls it

## Size

`small`: one function less in the client's list of needed functions.

## Order

Any time.

## Intent

No dead work (owner, 2026-12-31). A client bundle holds only what the client runs.

## Context

Found while moving the rewrites into parse, 2027-01-01. The client rewrites and checks a live value, then encodes it.
Only the server parses params. But the client asks for the params parse function of each route, so it is in the cache,
in the answer of the metadata route and in the bundle.

## Direction

Look first for any path that does call it: a batch, a mapped param, a server that is itself a client. None → take it out of
what the client needs, and the metadata route stops sending it.

A second small thing beside it: `copyData` (`packages/core/src/runtypes/rewrittenCopy.ts`) copies a subclass of `Map` or
`Set` as a plain `Map` or `Set`, and an `Error` as a plain object. Say if any value a route holds can meet that.

## Docs

None, unless a page lists what the client loads.

## Done when

- No client bundle holds a params parse function, pinned by a test, and the client size on the site is refreshed.
- The simplify-comments pass ran on every touched source file, as its own commit.
