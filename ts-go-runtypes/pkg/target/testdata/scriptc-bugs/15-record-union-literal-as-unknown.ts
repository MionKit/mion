// scriptc 0.5.1 bug 15: A `Record<string, number>` read as `unknown` segfaults once an object literal fills a record union.
//
// The literal only has to reach a `Record<string, number> | {kind: 'x'}` parameter somewhere in the program. After that,
// `typeof` on any `Record<string, number>` seen as `unknown` crashes the binary with a segmentation fault. Drop the
// `take` call and it prints `object`, as Node does.

function take(v: Record<string, number> | {kind: 'x'}): void {}
take({x: 1});
const r: Record<string, number> = {a: 1};
const u: unknown = r;
console.log(typeof u); // node: object
// scriptc binary: segmentation fault (exit 139)
