---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-27
---

# A branded template is lost inside another type

## Size

`complex`, since it is breaking: one area, how the compiler reads an intersection of a text type and a brand, with a
type id change.

Final size: `complex`, as sized.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it before that release.

## Intent

A branded template (a text pattern with a type-only mark) is checked as a text with its pattern. That works alone, in
a property, in an array and in a union. It must also work in the two places below.

## Context

Reproduced on `main` with `mion compile`, 2026-12-27:

```ts
type Id = `id-${string}` & {__brand: 'x'};

createValidateFn<`x-${Id}`>()('x-zz'); // true, must be false: only 'x-id-…' fits
createValidateFn<Partial<Id>>(); // build error: `toString` (a function), `charAt` (a function), and 49 more
```

- Nested template: TypeScript keeps the branded part as a placeholder, not as text. The compiler has no rule for that
  placeholder, so it matches any text. No message says so.
- `Partial<Id>`: TypeScript maps over the intersection and gives an object with every text method. `Partial<string>`
  stays `string` in TypeScript, so a user expects the same here.
- No prior discussion.

## Direction

1. Nested template: read the branded placeholder as the template it holds, so the outer pattern holds the inner one.
2. `Partial`, `Required` and `Readonly` of a branded text: give the branded text back, as TypeScript does for a plain
   one. If the mapped type no longer shows what it came from, stop and report that instead of guessing.

The type id of case 1 changes, so the disk cache version goes up: main's value + 1 at merge time. The implementer plans
the details.

## Limits

A template with a `string` placeholder still takes any text in that place, as in TypeScript.

- A mapped type gives its source back only when it is written over `keyof T` of a type parameter, and every property of
  the source fits it. `Pick`, `Omit`, `{[K in keyof Id]: …}` on a fixed type and `{[K in keyof T]: boolean}` stay objects.
- `{}` is no `Partial<Id>` to mion, though TypeScript lets it be one.
- A record key with only branded literals inside (`` Record<`x-${'red' & Brand}`, number> ``) stays the open pattern
  `` `x-${string}` ``, since no key rule is one single text. So `{'x-zz': 1}` passes.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Each example above gives the right answer, through both call shapes (`getRunTypeId<T>()` and
  `getRunTypeId(value)`).
- Case 1 also holds for errors, parse, the JSON schema and a record key, and its mocks validate.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: one PR for the text types (approved 2027-01-01)

Built together with "`Uppercase<string>` and two joined templates accept any value", whose plan holds the steps. Wider
than the direction above, approved in the plan:

- Every branded primitive in a placeholder loses its brand, not only a template: `` `x-${number & Brand}` `` is
  `` `x-${number}` ``, and a branded literal or enum is written into the text. `` `x-${string & Brand}` `` takes the id of
  `` `x-${string}` ``, without which `mion api-types` refused it.
- `Partial`, `Required`, `Readonly` and a user's own copy give back any branded primitive: a number, a format
  (`Partial<TF.Email>` is `TF.Email`, where it accepted only `{}`), also beside another brand.
- A case type over a branded text keeps the text: `Uppercase<Id>` is `` `ID-${string}` ``.
