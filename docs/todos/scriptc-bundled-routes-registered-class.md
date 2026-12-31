---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# scriptc: bundled routes do not work with a registered class

## Size

`medium`: the bundled files of a native client need the class handlers, with a test that runs them.

## Order

After the update to scriptc 0.6.1, before the scriptc strict feature.

## Why

A client built with bundled routes gets its own copy of the generated functions, under `api/types/`. With
`--target scriptc` that copy is wrong for a class registered with `registerClassSerializer`.

```ts
class Tick { constructor(public n: string) {} }
registerClassSerializer(Tick, {deserialize: (d) => new Tick(d.n)});
// one route: save(a: Tick | Record<string, string>): Promise<Tick>
```

1. **The decoder throws.** It calls the class's handler with no import: `ReferenceError: __rtcs_TAoGLj0 is not defined`.
   An encoder of a class with its own `serialize` has the same call and no import.
2. **The encoder picks the wrong member.** `save(new Tick('x'))` writes `[[1,{"n":"x"}]]`. Right: `[[0,{"n":"x"}]]`. The
   other functions of a native build make the exact-class check first (`__rtcsIs_<id>`). The copy does not, because it
   could not import it either.
3. **The files are `.js` but hold TypeScript** (`import type`, `: FnTypeEntry`), and so does the handler module. Node
   refuses to load them: `SyntaxError: Unexpected token '{'`.

## Context

- How it was run: a resolver test with `ClientRoutes: bundle`, `Target: scriptc`, `EmitMode: ts` wrote the files. Node
  then ran the encoder and the decoder with the types stripped, for 1 and 2, and as written, for 3. A whole native
  client was not built.
- 1 and 3 do not come from the exact-class check: the call and the types were there before it.
- `renderApiBundle` in `ts-go-runtypes/pkg/compiler/resolver/apigen.go` renders the copy with `EmitFunctions` and
  `Profile.ForPlainFunctions()`. `factory.slots` in `typefunctions/printclosure.go` returns the names to import only when
  it prints types, so this copy gets none.
- `atomicEncodeDispatch` in `union_flat_layout.go` writes the exact-class check only in typed output. That condition goes
  once the copy can import it.

## Direction

The copy imports what it calls and is valid in the language of its file. Its class handlers are the ones the program's
`registerClassSerializer` calls fill, not a second set that stays empty.

## Done when

- A native client with bundled routes sends and reads a `Tick`, with the JSON a Node client writes.
- A test loads the bundled files and runs both functions.
