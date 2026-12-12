// scriptc 0.5.1 bug 9: A typed `Set` of a recursive union, passed from untyped code, throws.
//
// `ReadonlySet<string | number>` works. An array of objects holding such a `Set` throws the same way.

type Item = string | number | {readonly [key: string]: Item};
function count(items: ReadonlySet<Item>): number { return items.size; }
const holder: any = {count};
console.log(holder.count(new Set([1, 'a'])));
// binary: Uncaught TypeError: expected set<union:...> at $[0], got Set   (node: 2)
