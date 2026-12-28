// scriptc 0.5.1 bug 33: A `Map` or `Set` holding its own record fails a checked cast to another type of the same shape.
//
// Both types say the same, but the cast wants a map of the second type's record. A record that does not hold itself
// passes the same cast. So does a cast to the type the value was built as. A map cast to one of a class fails too:
// `expected map<string,object:Account> at $, got Map`.
//
// Expected: the build prints `0`, as Node does; it throws `expected map<string,record:…> at $.kids, got Map`.

interface Tree { kids: Map<string, Tree> }
type SameTree = {kids: Map<string, SameTree>};
const loose: unknown = {kids: new Map<string, SameTree>()} as SameTree;
console.log((loose as Tree).kids.size);
