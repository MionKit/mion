// scriptc 0.5.1 bug 3: An object literal typed as a recursive JSON union throws at run time.
//
// Node runs this fine. The binary builds and then throws.
//
// The same literal returned from a function typed `any`, then assigned to `Doc`, works. So does the same shape with
// other key names (`{p: {a: {b: [{c: [{x: 0}, {y: 's'}]}]}}}`).

type V = string | number | boolean | null | V[] | {[key: string]: V};
type Doc = {[key: string]: V};
function make(): Doc {
  return {p: {at: {anyOf: [{prefixItems: [{x: 0}, {y: 's'}]}]}}};
}
console.log(JSON.stringify(make()));
// binary: Uncaught TypeError: a '{ [key: string]: (...)[] | boolean | number | null | ... | string }' value is not
// representable in the target union (a value narrowed or asserted past it still held it)
