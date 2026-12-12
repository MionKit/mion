// scriptc 0.5.1 bug 11: A keyed write into an object with declared fields and an index signature does not compile.
//
// Any build, strict or not, refuses the write when a declared field's type differs from the index signature's value.

type Row = {a: string; [key: string]: number | string};
const src: Row = {a: 'x', b: 2};
const out: Row = {a: src.a};
for (const k in src) {
  if (k === 'a') continue;
  out[k] = src[k]!;
}
console.log(Object.keys(out).length); // node: 2
// error SC1090: dynamic keyed writes to '{ a: string; [key: string]: number | string }' (a declared field's
// type cannot take the index signature's value at runtime) is not supported yet
