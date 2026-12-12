// scriptc 0.5.1 bug 6: An array, `Set` or `Map` intersected with a brand does not compile.
//
// A collection intersected with an object of optional symbol-keyed members fails SC2008, and every function taking it
// fails SC2009. `// scriptc-allow SC2009` does not help. A branded `string` compiles, and so does a brand on the
// element.

declare const brand: unique symbol;
type Unique = number[] & {readonly [brand]?: {uniqueItems: true}};
// scriptc-allow SC2009
function count(list: Unique): number { return list.length; } // SC2008: this intersection resolves to no runtime shape
console.log(count([1, 2]));
