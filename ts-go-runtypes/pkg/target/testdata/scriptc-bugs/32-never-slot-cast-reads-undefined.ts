// scriptc 0.6.1 bug 32: Casting an `unknown` value to a tuple with a `never` slot throws when the slot is `undefined`.
//
// The cast checks the slots, and a `never` slot refuses only `undefined`: `[1, 2]` passes the same cast, and
// `[number, undefined]` takes `[1, undefined]`. So does an object member: `{b: undefined}` cast to `{b: never}` throws.
//
// Expected: the build prints `2`, as Node does; it throws `expected number at $[1], got undefined`.

const raw: unknown = [1, undefined];
const pair = raw as [number, never];
console.log(pair.length);
