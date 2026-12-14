// scriptc 0.5.1 bug 20: `typeof` over a cast property read that matches several union arms does not compile.
//
// `typeof (v as H).next === 'object'` fails SC1090 ("bind the value to a const first") when `next` is
// `null | A | B`. Casting the operand, `typeof ((v as H).next as object | null)`, compiles and runs the same.
//
// Expected: the build passes and prints `1 0`, as Node does.

type A = {kind: 'a'; n: number};
type B = {kind: 'b'; n: number};
type H = {k: string; next: null | A | B};
type U = H | {k: 'z'};
function isA(v: U): number {
  if (typeof (v as H).next === 'object' && (v as H).next !== null && (v as H).next!.kind === 'a') return 1; // SC1090
  return 0;
}
console.log(isA({k: 'x', next: {kind: 'a', n: 1}}), isA({k: 'x', next: null}));
