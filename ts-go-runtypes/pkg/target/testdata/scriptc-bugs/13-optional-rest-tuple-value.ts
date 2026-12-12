// scriptc 0.5.1 bug 13: A tuple with an optional element cannot hold a value.
//
// Expected: the build passes and prints `1`. Without `--strict` it builds with warning SC6104 and holds `t` as a
// checked dynamic value.

type T = [string, number?];
const t: T = ['a'];
console.log(t.length); // node: 1
// --strict --tier static-only: error SC2001: values of type 'T' cannot be compiled yet
// error SC2004: uses of 't' inherit the blocker on its declaration
