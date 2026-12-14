// scriptc 0.5.1 bug 21: A tuple holding itself through an array does not compile statically.
//
// `scriptc build --strict --tier static-only` fails with SC2009: "the array shape is supported, but its element type
// 'C' does not compile". A plain build passes. The tuple holding itself through a union (`[string, C | null]`), or an
// object holding itself through an array, compiles.
//
// Expected: the strict build passes and prints `["a",[["b",[]]]]`, as Node does.

type C = [string, C[]];
function make(): C {
  return ['a', [['b', []]]];
}
console.log(JSON.stringify(make()));
