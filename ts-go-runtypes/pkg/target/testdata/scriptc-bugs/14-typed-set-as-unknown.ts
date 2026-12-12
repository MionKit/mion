// scriptc 0.5.1 bug 14: A typed `Set` or `Map` cannot be passed where `ReadonlySet<unknown>` is expected.
//
// Same for a `Map` passed where `ReadonlyMap<unknown, unknown>` is expected. An array works: `number[]` into
// `unknown[]` passes a live view of the same array. A `Set<unknown>` slot has another memory layout than
// `Set<number>`, so scriptc could only pass a copy, which differs from Node once the callee keeps the set or the
// caller changes it. The fix is a live view of a typed `Set` / `Map` in a dynamic slot, as arrays have.

function count(s: ReadonlySet<unknown>): number { return s.size; }
console.log(count(new Set<number>([1, 2]))); // node: 2
// error SC1090: 'Set<number>' values where 'Set<unknown>' is expected is not supported yet
