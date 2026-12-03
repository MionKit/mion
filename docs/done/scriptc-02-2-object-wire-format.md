---
type: feature
spec: guidelines
status: done
created: 2026-12-03
updated: 2026-12-03
---

# 2.2: In static builds, send handler params and union envelopes as JSON objects, not tuples

**Needs first:** the static, strongly typed function emit work, merged. This is step 2.2 of the native
compile plan: after that work, before the generated static router.

## Intent

scriptc's fast JSON parser (`JSON.parse(text) as T` straight into the native layout) never handles a
tuple: its compiler's support check rejects every tuple type (`@scriptc/compiler` 0.4.17,
`dist/backend/llvm/dyn.js`, `jsonSchemaSupported`: `if (!shape || shape.tuple) return false`), and the
runtime schema has no tuple kind (`scr_json.h`, `SCR_JSCHEMA_*`). A tuple target falls back to a full
untyped parse plus a checked conversion: correct, but slower and heavier in memory, the main goal of
native builds. mion sends every handler's params as a tuple, and enveloped unions as
`[index, payload]`, so every request of a native build takes the slow route.

Keep the developer experience exactly as it is (positional handler params, positional client calls)
and change only the JSON mion generates in static builds: params as an object keyed by position,
envelopes as an object. Records are on scriptc's fast path, and optional members are supported there,
which optional tuple slots are not. Normal builds keep tuples. This is a workaround for a scriptc gap: a
scriptc contribution adding tuples to the fast parser is planned separately, and once it lands this
format can be removed.

```ts
// handler and client call: unchanged
mion.route((ctx, id: string, opts?: Opts) => ...)
routes.users.getById('USER-123')

// wire, normal builds (unchanged):  ["USER-123"]
// wire, static builds:               {"0": "USER-123"}   // an absent optional param is an absent key
// envelope, normal: [2, "x"]   static: {"i": "2", "v": "x"}
```

## Direction

- Params: an object with keys `"0"`, `"1"`, … (positions, so renaming a parameter changes nothing).
  Optional params are optional members; a rest param is one array member. Only static builds send it;
  normal builds keep the tuple.
- Union envelopes produced by mion's JSON functions: an object with an index member and a payload
  member. The printed wire types and parse types follow.
- A user's own tuple type used as data keeps its tuple JSON: it is the user's type. Its slow parse
  under scriptc is a known cost until scriptc supports tuples.
- The router accepts both formats, in every build: a static server must still answer a client that sends
  tuples (a client built outside mion, or a normal-build client), and a normal server may receive objects.
  Responses follow the server's build. Keep the second format's cost off the normal path.
- Not breaking for normal builds. Clients that speak a static server's wire directly see objects in
  responses: note it in the static build docs.
- What gets simpler: the fixed-length params forms built only because optional tuple slots cannot be
  native values, and the tuple-based typed parse targets in static builds. Remove what static builds
  no longer need.
- Specs on main that describe tuple bodies for the generated static router and the platform adapter
  must be updated to the object form in the same PR.
- Check under scriptc (opt-in test) that a request body parses on the fast path: the coverage
  report's checked conversion, and no slow-route fallback for valid input.
- The implementer plans the details: where the format lives (client serializer, router body parser,
  generated functions), batches, headers, and the exact envelope keys.

## Docs

The page that describes the wire format and union encoding (the JSON round trip page): the static
build format next to the normal one. The static build section of the docs: what goes on the wire and that
the router accepts both.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Static builds send params and union envelopes as objects; normal builds keep tuples; handler and
  client code are unchanged.
- The router accepts both formats in every build (tests for each pairing).
- In a static build no tuple is a mion-generated parse target; under scriptc a valid request body takes
  the fast parse.
- Specs that describe tuple bodies for the static router and the platform adapter are updated.
- `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own.

## What shipped (plan approved 2026-12-03)

- Static emit only for the wire types and functions:
  - Every route params root: `W_` / `WP_` / `TP_<id>` are objects keyed by position (`{'0': A; '1'?: B; '2'?: C[]}`).
    An absent optional is an absent key, the rest is one array member, optional on the wire. No params is
    `{[key: string]: never}`. A key past the last param is ignored in every build: the typed parse never reads it.
    Error paths stay `[i]`, rest item `[fixed + j]`.
  - Removed: the fixed length tuple `TP_`, the union of fixed length tuples parse form, the widened view
    restore and the `fixedForm` flag of `static-sites.json`.
  - Union envelopes: `{i: '<index>', v: <payload>}`. The index is a string: scriptc 0.4.17's fast parser takes a
    string literal discriminant, never a number one. The parse form is one arm per index, or `{i: string; v: M}`
    when merged. Static builds never send a sub-wrapped key.
  - Map entries: `{k: key, v: value}` objects, not `[key, value]` pairs: a pair is a tuple, which takes scriptc's slow
    parse. Two Maps' entries in one parse payload merge into one `{k; v}` shape.
  - Route params get an id of their own in a static build (the params slots, the fns and `chain.json`), so a user's
    tuple type of the same shape keeps its tuple form. Normal builds, their ids and the disk cache are unchanged.
- Every non-static build reads both forms. The dynamic router turns a params object into the params list, in
  dispatch (its non-array branch) and in batch mappings, both through one helper. The generated union decoders
  read `{i, v}`, only an index text the encoder writes, on the branch a tuple never reaches; the Map decoder reads
  `{k, v}` entries when the first entry is not a pair. So the normal
  decoders' code changed, their tuple path did not. Normal builds still send tuples.
- Not built here: a static server reading the tuple form. A static build's decoders read the object form only;
  spec 04's tuple fallback owns the "static server + tuple" pairing of the Done when line.
- The JSON Schema documents of a static build describe the `{i, v}` envelope.
- The batch mapping cache key now holds the param position: two batches mapping one source into different
  params of one target no longer share a handler.
- Spec 04 (static router): the body parser picks the object form (fast path) or a tuple fallback by the first
  byte of the params value, never by a failed parse. The tuple fallback set is generated only for params roots
  and the envelopes inside them, apart from the fast path, and its slow scriptc route is expected.
- Specs 04, 05, 06, 09 and the general plan follow the object form. Docs: JSON round trip page, Static Output on
  the Wire section.
- The opt-in scriptc test checks with gdb, when gdb is installed, that every valid body takes the fast parse.
