// scriptc 0.6.1 bug 3: An object literal typed as a recursive JSON union throws at run time.
//
// Node runs this fine. The binary builds and then throws.
//
// The same literal without the outer `p`, or with the two objects in one array, works.

type V = string | number | boolean | null | V[] | {[key: string]: V};
type Doc = {[key: string]: V};
function make(): Doc {
  return {p: {at: {q: [{b: [{x: 0}]}, {b: [{y: 's'}]}]}}};
}
console.log(JSON.stringify(make()));
// binary: Uncaught TypeError: a '{ [key: string]: (...)[] | boolean | number | null | ... | string }' value is not
// representable in the target union (a value narrowed or asserted past it still held it)
