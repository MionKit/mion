// scriptc 0.5.1 bug 18: `new Date(s)` runs on the dynamic tier when `s` was narrowed to string out of `string | 0`.
//
// The same read with `s as string`, out of `string | null`, or passed to a `string` parameter compiles static.
//
// Expected: `scriptc build --strict --tier static-only` passes, as the `as string` form does.

type C = [string | 0];
function parse(v: C): Date | undefined {
  const s = v[0];
  if (s === 0) return undefined;
  if (typeof s !== 'string') throw new Error('expected a string');
  return new Date(s); // SC6107: parse compiles to the dynamic tier
}
console.log(parse(['2026-01-02T00:00:00.000Z'])!.toISOString());
