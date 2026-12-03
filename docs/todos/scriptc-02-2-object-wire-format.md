---
type: feature
spec: guidelines
status: blocked
created: 2026-12-03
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
// envelope, normal: [2, "x"]   static: {"i": 2, "v": "x"}  // exact key names: implementer's choice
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
