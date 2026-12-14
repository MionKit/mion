// scriptc 0.5.1 bug 16: A checked cast never checks a tuple slot typed by a number literal.
//
// `v as W` accepts `[2, 3]` for `[0, number] | [-1, {...}]`. No `w[0] === ...` arm then matches, and the binary aborts
// at the throw after them instead of throwing (mion's typed union decoders read their wire this way). A root number
// literal fails the same way: `v as 0 | 'label'` accepts `1` (a typed parse of a mixed enum).
//
// Expected: a `TypeError` on the cast, like any other slot of the wrong type.

type W = [0, number] | [-1, {k: string}];
function f(v: unknown): string {
  let w: W;
  try {
    w = v as W;
  } catch (e) {
    if (!(e instanceof TypeError)) throw e;
    return 'shape';
  }
  if (w[0] === 0) return 'num';
  if (w[0] === -1) return 'obj';
  throw new Error('bad index');
}
console.log(f(JSON.parse('[2,3]'))); // node: throws `bad index`
// scriptc binary: aborts (exit 134), "a narrowed value does not have the type its narrowing proved"
