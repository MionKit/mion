---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-31
---

# A user's own type named `Map` or `Set` is read as the built-in one

## Size

`medium`: one check, but it runs for every type, and the types it changes get another id. Breaking for them.

## Order

Part of the one breaking release. Build it after `readonly-map-and-set-as-data`, which moves the check to one function.

## Intent

The type decides, never its name alone.

## Context

Run on `main`, 2026-12-31:

```ts
class Map {
  k = 'a';
}
createValidateFn<Map>()({k: 'a'}); // false, should be true
```

- mion asks only for the name. For `URL`, and for `ReadonlyMap` / `ReadonlySet` once that todo is done, it also asks
  that TypeScript's own library declares the type.
- The type has to be in a module: at the top of a script file it merges with the global one.

## Direction

Ask the same question for `Map` and `Set` in `NativeClassName` (`typeid/nativecollection.go`). A type of a module that adds members to the global
`Map` stays the built-in one. The implementer plans the details.

## Docs

None: nobody has to know.

## Done when

- The example is `true`, for a class and an interface, named `Map` or `Set`, through both call shapes.
- The ids and the generated code of real `Map` and `Set` types are the same as before.
- The release notes name the change.
- The simplify-comments pass ran on every touched source file, as its own commit.
