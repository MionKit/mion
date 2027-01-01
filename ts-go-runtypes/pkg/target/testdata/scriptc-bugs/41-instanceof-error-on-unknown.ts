// scriptc 0.6.1 bug 41: `instanceof Error` on an `unknown` parameter compiles the whole function to the dynamic tier.
//
// `Error.isError(v)` and `instanceof Error` on a caught value stay typed. scriptc 0.5.1 types all three.

function text(v: unknown): string { return v instanceof Error ? v.message : 'none'; } // --strict: SC6107
console.log(text(new Error('x')));
