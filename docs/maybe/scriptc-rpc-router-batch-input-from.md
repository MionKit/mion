---
type: feature
spec: guidelines
status: maybe
created: 2026-12-10
---

# `scriptc` RPC Router: Batch `inputFrom` Wire Shape

## Context

There is no `scriptc` plan for `@mionjs/router` yet. This note records a constraint for when the RPC router is compiled with `scriptc`.

## Constraint

In a batch with `inputFrom`, the client sends a `null` placeholder in the JSON request body for each mapped parameter slot (`packages/rpc-router/src/batches.ts:415-426`). On the server, `createMappingHandler` overwrites that slot in `ctx.request.body[toId]` with the live JS return value of the source route (`Date`, `Map`, `Set`, `bigint`, etc.) before the target route runs.

- Under `restoreFromJson` + `validate`, live `Date`/`Map`/`Set` values survive only because `restoreFromJson` leaves non-string/non-array values untouched (`typeof v === 'string' ? new Date(v) : v`).
- Under strict wire `parse` (and especially under `scriptc` typed JSON decoding), a mapped slot cannot be parsed as wire JSON:
  - Before mapping, the wire JSON carries a placeholder (`null` or omitted).
  - After mapping, the slot holds a live runtime value from the source handler, not wire JSON.

## Direction for a `scriptc` RPC router

- Treat `inputFrom`-mapped parameter slots as optional (or `null`able placeholder) in the batch target's wire JSON input type, decode only the unmapped JSON arguments with wire `parse`, and splice the live mapped values from the source handler directly into the typed handler arguments afterwards (never passing live handler return values back through a wire JSON parser).
