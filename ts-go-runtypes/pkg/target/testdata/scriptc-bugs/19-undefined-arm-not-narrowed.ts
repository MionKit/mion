// scriptc 0.5.1 bug 19: A union value checked as undefined does not narrow into a tuple slot typed `undefined | null`.
//
// `typeof v === 'undefined'` (or `v === undefined`) leaves v as `string | undefined` for the conversion. Every cast
// (`v as undefined`, `<undefined>v`) fails the same way, and `v as never` builds but throws at run time. `void v` builds.
//
// Expected: the build passes and prints `[0,null] [1,"a"]`, as Node does.

type W = [0, undefined | null] | [1, string];
function encode(v: string | undefined): W {
  if (typeof v === 'undefined') return [0, v] as W; // SC2003: expected 'null | undefined', got 'string | undefined'
  return [1, v] as W;
}
console.log(JSON.stringify(encode(undefined)), JSON.stringify(encode('a')));
