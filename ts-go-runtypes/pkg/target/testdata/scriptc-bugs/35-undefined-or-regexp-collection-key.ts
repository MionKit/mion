// scriptc 0.5.1 bug 35: A `Set` item or `Map` key of `undefined`, `void` or `RegExp` does not compile.
//
// `new Set<RegExp>()` and `new Map<undefined, number>()` stop the same way.

const items = new Set<undefined>();
items.add(undefined);
console.log(items.size); // node: 1
// error SC1090: Set elements of type 'undefined' (Set elements must be numbers, strings, booleans, bigints, identity
// references, or supported unions) is not supported yet
