---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-31
---

# A user's own type named `Map`, `Set`, `Date` or `RegExp` is read as the built-in one

## Size

`complex`: one check, but it runs for every type, and the types it changes get another id. Breaking for them.

Final: `complex`. One function decides, two of its callers changed; the rest is tests.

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

Only the global type of that name, declared in a `.d.ts`, is the built-in one (`NativeClassName`,
`typeid/nativecollection.go`). A module that adds members to the global `Map` keeps it the built-in one.

## Docs

None: nobody has to know.

## Done when

- The example is `true`, for a class and an interface, named `Map`, `Set`, `Date` or `RegExp`, through both call shapes.
- The ids and the generated code of the real types are the same as before.
- The release notes name the change.
- The simplify-comments pass ran on every touched source file, as its own commit.

## Plan: the global type of that name, from a `.d.ts` (approved 2027-01-01)

Decided at approval:

- `NativeClassName` answers only for the global type of that name that a `.d.ts` declares. Not "the bundled library only":
  a polyfill's global `.d.ts` on an ES5 `lib` must stay the built-in.
- `ReadonlyMap` / `ReadonlySet` follow the same rule, so a global merge that adds members keeps them built-in too.
- `Date` and `RegExp` had the same bug and the same line fixes them, so they are part of this.
- A `google.maps.Map` or a package's own exported `class Map` is the author's type.
- No cache version bump: an own type gets a new id, and no id gets another body.

### Change

- `typeid/nativecollection.go`: the rule above.
- `projectClass` (`serialize.go`) and `globalClassName` (`metastrip.go`) used it as the symbol's name: they read the symbol.

### Tests

Ids of the real types pinned; own class and interface, generic and not, for every name; two own `Map` classes in one
union; a module that adds members to the global `Map`; an own `.d.ts` with a module-level `class Map`; own types alone,
in a list, a record and a union beside the real one, in validate, JSON, mocks and the JSON schema, on Node and in a scriptc
build; the converter and the brand stripper. Output of the corpus is byte for byte the same as before, except the new `ownNatives` test.
