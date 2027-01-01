// scriptc 0.6.1 bug 40: A `Date` or bigint method called on a record's value has no lowering.
//
// `(v['a'] as Date).getTime()`, `v['a']?.getTime()` and a typed local all compile. scriptc 0.5.1 compiles it.

function first(v: Record<string, Date>): number { return v['a']!.getTime(); } // SC2020: 'Date' ... has no scriptc lowering yet
console.log(first({a: new Date(1)}));
