// scriptc 0.5.1 bug 42: A case type over an open text (`Uppercase<string>`) is an untyped value, not a string.
//
// So a `Map` or `Set` of one is another type than the same `Map` of `string`, and a cast between them throws. Its
// string members (`code.length`) do not build either (SC2020).
//
// Expected: `1`, as in Node.

const counts: unknown = new Map<string, number>([['AB', 1]]);
console.log((counts as Map<Uppercase<string>, number>).size);
// error: expected map<dyn,f64> at $, got Map
