// scriptc 0.5.1 bug 2: No lowering for members of a string branded with a tuple parameter.
//
// A string intersected with an object whose (optional) property holds a tuple loses its stdlib lowering. Arrays of
// objects holding such a string lose `.length` when read through a property chain. mion's generated `T_<id>` types
// spell a preset like `TF.Lowercase` as `TF.String<{mockSamples: [...]; ...}>`, so they hit this.
//
// The same code compiles when the tuple becomes an object (`{__p?: {s: 1}}`), when the array is a local (`const m =
// v.m; m.length`), or when it is a top-level parameter (`function count(m: {h: L}[])`).

type L = string & {__p?: ['a']};
function low(v: {h: L}): string { return v.h.toLowerCase(); } // SC2020: 'L.toLowerCase' has no scriptc lowering
function count(v: {m: {h: L}[]}): number { return v.m.length; } // SC2020: '{ h: L; }[].length' has no lowering
console.log(low({h: 'AB' as L}), count({m: []}));
