// scriptc 0.6.1 bug 39: The check of a cast is skipped when every use of the constant reads a field into an untyped place.
//
// The places: `console.log`, `JSON.stringify`, a template, a `return` typed `unknown`. One use of the whole value, or one
// typed use, brings the check back. `--strict` refuses the program (SC6107), `--tier static-only` keeps the check. scriptc
// 0.5.1 always checks it.

const wire = JSON.parse('{"a":"x"}') as {a: number};
console.log(wire.a); // Node: x, it has no checks. Native should throw `expected number at $.a, got string`; it prints x
