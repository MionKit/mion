---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Two rare types `createRemoveUnknownKeysFn` gets wrong

## Size

`medium`: the remover only, one fix in the code it writes and one in its TypeScript form.

## Order

After the breaking release.

## Intent

The type decides: a key the type has is never removed, and the code we write always compiles.

## Context

Found in the review of the parse and unknown key fixes, on `main`, 2027-01-01.

1. A key that a class has as a getter is removed from a plain object:

```ts
class Person {
  first = 'a';
  get full(): string {
    return this.first;
  }
}
createRemoveUnknownKeysFn<Person>()({first: 'a', full: 'a'} as Person); // {first: 'a'}
```

2. The TypeScript output for this type does not compile (`TS2339`, `TS2345`):

```ts
type Holder = {u: {id: number}[] | Date | Map<string, {a: number}>};
```

## Direction

For 1, first look at what validate, parse and the encoders do with the same value: the remover must do as they do. For 2,
the fix belongs in the typed form only, the JavaScript stays as it is.

The implementer plans the details.

## Docs

Docs: none, because the documented behaviour is what the fix restores.

## Done when

- Both examples are tests, through both call shapes, the second one type checked.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
