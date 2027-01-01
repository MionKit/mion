// scriptc 0.6.1 bug 42: A case type over an open text (`Uppercase<string>`) is an untyped value, not a string.
//
// So a `Map` of one is another type than the same `Map` of `string`, and a cast between them throws. Its string
// members on a field (`row.code.length`), and `.size` of such a `Map` or `Set`, do not build either (SC2020).
//
// Expected: `true`, as in Node; the build throws `expected map<dyn,f64> at $, got Map`.

const counts: unknown = new Map<string, number>([['AB', 1]]);
function isMap(value: Map<Uppercase<string>, number>): boolean {
  return value instanceof Map;
}
console.log(isMap(counts as Map<Uppercase<string>, number>));
