// scriptc 0.5.1 bug 23: A generic value walker does not compile once it is instantiated with a primitive.
//
// `scriptc build` fails with SC2020: "'T & object & any[].length' is part of the standard library types but has no
// scriptc lowering yet (instantiating 'eq' with <number>)". After `Array.isArray` narrows a `T`, the member read on
// the narrowed intersection has no lowering. Without the `eq<number>` call the build passes, but `--strict` refuses
// every instantiation as dynamic tier (SC6107).
//
// Expected: the build passes and prints `true`, `false` and `false`, as Node does.

function eq<T>(a: T, b: T): boolean {
  if (a === b) return true;
  if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null) return false;
  if (Array.isArray(a) && Array.isArray(b)) {
    if (a.length !== b.length) return false;
    for (let i = 0; i < a.length; i++) if (!eq(a[i], b[i])) return false;
    return true;
  }
  return false;
}
console.log(eq<number[]>([1, 2], [1, 2]));
console.log(eq<number[]>([1, 2], [1, 3]));
console.log(eq<number>(1, 2));
