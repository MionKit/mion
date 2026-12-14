// scriptc 0.5.1 bug 18: `new Date(slot)` runs on the dynamic tier when `slot` was narrowed to string out of `string | 0`.
//
// The same read with `slot as string`, out of `string | null`, or passed to a `string` parameter compiles static.
//
// Expected: `scriptc build --strict --tier static-only` passes, as the `as string` form does.

type CompactSlot = [string | 0];
function parse(v: CompactSlot): Date | undefined {
  const slot = v[0];
  if (slot === 0) return undefined;
  if (typeof slot !== 'string') throw new Error('expected a string');
  return new Date(slot); // SC6107: parse compiles to the dynamic tier
}
console.log(parse(['2026-01-02T00:00:00.000Z'])!.toISOString());
