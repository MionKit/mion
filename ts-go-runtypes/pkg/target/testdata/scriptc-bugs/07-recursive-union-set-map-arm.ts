// scriptc 0.5.1 bug 7: A recursive union with a `Set` or `Map` arm does not compile.
//
// The same union without the `Set` and `Map` arms compiles.

type V = string | number | Set<V> | Map<string, V> | V[];
function size(v: V): number { return Array.isArray(v) ? v.length : 0; } // SC2009
console.log(size([1, 'a']));
