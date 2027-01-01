// scriptc 0.6.1 bug 36: A `Set` narrowed from `unknown` to one of another item type throws.
//
// A type guard is checked again at run time, item type included, so an empty set of numbers is no set of texts. A `Map`
// fails the same way. An object narrowed to another object type passes.
//
// Expected: the build prints `0`, as Node does; it throws `expected set<string> at $, got Set`.

function isTexts(value: unknown): value is Set<string> {
  return value instanceof Set;
}
const loose: unknown = new Set<number>();
if (isTexts(loose)) console.log(loose.size);
