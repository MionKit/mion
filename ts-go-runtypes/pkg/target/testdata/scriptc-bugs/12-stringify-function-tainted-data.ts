// scriptc 0.5.1 bug 12: A data type an optional function member flowed into cannot be stringified.
//
// Once a value whose type has an optional function member flows into a function-free data type, the data type's layout
// gains a function slot. Any `JSON.stringify` of that data type, or of one holding it, then fails the build, even a
// fresh literal.
//
// Expected: the build passes and prints `{"id":"x"}`. `(JSON.stringify as (x: unknown) => string)(plain)` builds.
//
// The same error comes from an inline annotation (`const w: {id: string; make?: () => unknown}` passed as `Data`), an
// optional method, a `Partial<>` field, a function argument, a `push`, an assignment, a double cast through `unknown`,
// a generic function returning its `T extends Data` argument as `Data`, and a flow in two steps (`WithFn` into an
// anonymous `{id: string; note?: string}[]`, that array's element into `Data`). A required function member, a class
// field, a spread copy, or a flow through `unknown` and a type guard builds fine.

interface Data {id: string; note?: string}
interface WithFn extends Data {make?: () => unknown}
const list: Data[] = [{id: 'x', make: () => 1} as WithFn];
const plain: Data = {id: list[0]!.id};
console.log(JSON.stringify(plain)); // node: {"id":"x"}
// error SC3001: the LLVM backend does not support this construct yet (jsonStringify:func): JSON.stringify
// reaching a value of type func()=>dyn
