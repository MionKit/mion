---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# scriptc native binary: decoders return plain objects, not class instances

## Why

In a scriptc native binary, decoding a registered user class (one with `registerClassSerializer`) returns a plain
object: `instanceof` the class is `false` and its methods are missing. Node runs the same generated code and gets an
instance. `createRemoveUnknownKeysFn` on an unregistered class does the same in the binary, and its runtime check
then reports `expected <ClassName> at $, got object`.

Repro: a class with a method, `registerClassSerializer(Pt, {deserialize: (d) => Object.assign(new Pt(), d)})`,
then `createJsonDecoderFn<Pt>()(encode(new Pt()))`. Under node `r instanceof Pt` is `true`; in the binary it is
`false`. Seen on main before the typed bodies for class copies landed, so it is not caused by them.

## Direction

- Find where the instance is lost: the typed `h/<id>` handler module's `des`, the checked cast from the
  handler's return to `T_<id>` (a structural type, so scriptc may copy the instance into a plain layout), or the
  runtime library.
- Fix it in mion if the generated types cause it (for instance, type the handler result as the class, not its
  structural `T_<id>`). If it is scriptc's, write a standalone repro and report it to scriptc upstream.
- Add a native suite case that checks `instanceof` and a method call after decode, parse and unknown-keys copy.
