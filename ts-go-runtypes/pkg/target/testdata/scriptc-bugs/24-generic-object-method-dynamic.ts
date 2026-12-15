// scriptc 0.5.1 bug 24: A generic method of an object literal compiles to the dynamic tier.
//
// `scriptc build --strict` fails with SC6107: "visit (24-generic-object-method-dynamic.ts:12): compiles to the
// dynamic tier". The same body as a generic function or a generic class method compiles statically.
//
// Expected: the strict build passes and prints `2`, as Node does.

interface Visitor {
  visit<T>(value: T[]): number;
}
const v: Visitor = {
  visit<T>(value: T[]): number {
    return value.length;
  },
};
console.log(v.visit<number>([1, 2]));
