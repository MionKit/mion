// scriptc 0.6.1 bug 43: A getter of a class is not copied into an object type once the program reads `.constructor`.
//
// The read is on an untyped value, in any function. An optional key is then silently missing; a required one throws
// `expected string at $.text, got undefined`. Without `isPlain` the program prints `b`.
//
// Expected: `b true`, as in Node; the binary prints `undefined true`.

class Box {
  title = 'a';
  get text(): string {
    return 'b';
  }
}
function isPlain(v: any): boolean {
  return v.constructor === Object;
}
const value: unknown = new Box();
console.log((value as {title: string; text?: string}).text, isPlain({}));
