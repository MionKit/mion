---
type: fix
spec: guidelines
size: small
status: ready
created: 2027-01-02
---

# A deep readonly type without a conditional refuses an object with a method

## Size

`small`: how one member shape is read. Breaking: a function that refuses a value today accepts it, and the JSON loses the
empty object.

## Intent

A method is never data, so no generated function asks for one (the rule for every other object).

## Context

Found while `Readonly` of a built-in was made the built-in, 2027-01-02. Same on `main` before it.

```ts
type Deep<T> = {readonly [K in keyof T]: Deep<T[K]>};
class User {
  name = 'a';
  hi() {
    return 1;
  }
}
createValidateFn<Readonly<User>>()(new User()); // true
createValidateFn<Deep<User>>()(new User()); // false
createJsonEncoderFn<Readonly<User>>()(new User()); // '{"name":"a"}'
createJsonEncoderFn<Deep<User>>()(new User()); // '{"name":"a","hi":{}}'
```

- TypeScript maps a function to `{}`, so `hi` becomes a required member that holds an empty object.
- A function is no value of `{}` for mion, so the real `User` is refused.
- A deep readonly with `T extends (...args: never[]) => unknown ? T : …` in it works: the method stays a method.

## Direction

A mapped type made from a function type, without members of its own, is that function. `typeid.Readable` is the one place
both walks ask, and `copied_builtin.go` already follows a mapped member to what it was made from. Check `DataOnly<T>`:
it sees `{}` there and keeps the member, so the two sides would disagree. Say in the plan what the type then shows.

## Docs

None, unless the plan changes what `DataOnly<T>` shows.

## Done when

- The example accepts `new User()` in validate, parse, JSON and mocks, through both call shapes.
- Ids and generated code of every type without such a member stay byte for byte.
- The simplify-comments pass ran on every touched source file, as its own commit.
