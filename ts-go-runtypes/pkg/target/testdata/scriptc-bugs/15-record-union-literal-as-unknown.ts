// scriptc 0.5.1 bug 15: A `Record<string, T>` read as `unknown` segfaults once a call uses a union of it and an object.
//
// `Record<string, number> | {kind: 'x'}` only has to be the parameter or a type argument of one call in the program; no
// value of it is needed. After that, `typeof` on any `Record<string, number>` seen as `unknown` crashes the binary with
// a segmentation fault. The value type must match, and `{[key: string]: number}` crashes the same way. Drop the `take`
// call and it prints `object`, as Node does. So does a member that also declares a key (`{b: number; [k: string]: number}`).

function take<T>(v?: T): void {}
take<Record<string, number> | {kind: 'x'}>();
const r: Record<string, number> = {a: 1};
const u: unknown = r;
console.log(typeof u); // node: object
// scriptc binary: segmentation fault (exit 139)
