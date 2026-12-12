// scriptc 0.5.1 bug 10: A record keyed by a template literal does not compile under `--strict`.
//
// Plain `scriptc build` accepts it; `--strict --tier static-only` refuses the type outright (SC2006), so even a
// function that only reads it cannot be typed.

const r: Record<`id_${string}`, number> = {};
r['id_a'] = 1;
console.log(Object.keys(r).length);
// --strict: error SC2006: values of type 'Record<`id_${string}`, number>' cannot be compiled:
// this index signature is outside the supported shape
