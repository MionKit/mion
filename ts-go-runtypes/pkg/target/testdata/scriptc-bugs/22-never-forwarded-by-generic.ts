// scriptc 0.5.1 bug 22: A generic function forwarding a record instantiated with `never` to another generic fails.
//
// `scriptc build` fails with SC2002: "field 'make': '() => (number) => void' does not lift into
// '() => (number) => number' (instantiating 'wrap' with <number>)". `never` lowers as `number` in the parameter and
// as `void` in the return. Calling `check<never>` directly compiles.
//
// Expected: the build passes and prints `1` twice, as Node does.

interface Box<T> {
  make: () => (value: T) => T;
}
function ident<T>(): (value: T) => T {
  return (v: T) => v;
}
function check<T>(b: Box<T>): number {
  b.make();
  return 1;
}
function wrap<T>(b: Box<T>): number {
  return check<T>(b);
}
console.log(check<never>({make: () => ident<never>()}));
console.log(wrap<never>({make: () => ident<never>()}));
