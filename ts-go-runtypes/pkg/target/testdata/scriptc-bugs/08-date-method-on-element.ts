// scriptc 0.5.1 bug 8: A `Date` method called on an array element has no lowering.
//
// `v[0]!.getTime()`, `(v[0] as Date).getTime()` and a typed local or parameter all compile.

function first(v: Date[]): number { return v[0].getTime(); } // SC2020: 'Date' ... has no scriptc lowering yet
console.log(first([new Date(1)]));
