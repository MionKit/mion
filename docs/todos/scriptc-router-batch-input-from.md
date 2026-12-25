---
type: feature
spec: guidelines
size: complex
status: blocked
created: 2026-12-10
---

# `scriptc` RPC Router: Batch `inputFrom` Wire Shape

## Size

complex: crosses the router and the generated parse code, and changes the batch wire shape of mapped slots.

## Status

Blocked until `scriptc` is implemented in `@mionjs/router`.

## Intent

Record the wire-shape constraint for `inputFrom` batch parameter mapping so that when `@mionjs/router` adds `scriptc` support, mapped slots work with typed JSON decoding instead of trying to parse live runtime values as wire JSON.

## Direction

In a batch with `inputFrom`, the client sends a `null` placeholder in the JSON request body for each mapped parameter slot (`packages/rpc-router/src/batches.ts:413-425`). On the server, `createMappingHandler` overwrites that slot in `ctx.request.body[toId]` with the live JS return value of the source route (`Date`, `Map`, `Set`, `bigint`, etc.) before the target route runs.

- Under `restoreFromJson` + `validate`, live `Date`/`Map`/`Set` values survive only because `restoreFromJson` leaves non-string/non-array values untouched (`typeof v === 'string' ? new Date(v) : v`).
- Under strict wire `parse` (and especially under `scriptc` typed JSON decoding), a mapped slot cannot be parsed as wire JSON:
  - Before mapping, the wire JSON carries a placeholder (`null` or omitted).
  - After mapping, the slot holds a live runtime value from the source handler, not wire JSON.

Direction for a `scriptc` RPC router (the implementer plans the full details once `scriptc` is implemented in `@mionjs/router`):

- Treat `inputFrom`-mapped parameter slots as optional (or nullable placeholder) in the batch target's wire JSON input type.
- Under `scriptc` a typed encoder rejects a `null` placeholder in a root tuple slot that cannot hold `null`, so the batch `inputFrom` design must not route placeholders through it.
- Decode only the unmapped JSON arguments with wire `parse`, and splice the live mapped values from the source handler directly into the typed handler arguments afterwards (never passing live handler return values back through a wire JSON parser).

## Docs

None expected unless `scriptc` RPC router docs describe batch `inputFrom` wire shapes; if any page or example is touched, update it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- `@mionjs/router` compiled with `scriptc` handles `inputFrom` batch mappings cleanly without passing live source return values through a wire JSON parser.
- Tests cover `inputFrom` with non-JSON types (`Date`, `Map`, `Set`, `bigint`, etc.) under `scriptc`.
- The simplify-docs pass ran on every touched page (if any) and the simplify-comments pass ran on every touched source file, each committed on its own.
