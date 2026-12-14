// scriptc 0.5.1 bug 17: JSON.stringify writes a typed object's keys in its type's order, not the order they were set.
//
// Every object type with the keys `a` and `b` shares the layout of the first one, here `T`. `W` lists `b` first and
// `b` is set first, yet the binary writes `a` first (mion's keyed encoders write required members, then optional ones).
//
// Expected: `{"b":1,"a":null}`, the insertion order, as in Node.

type T = {a?: unknown; b: number};
type W = {b: number; a?: unknown};
function encode(v: T): W {
  const w: W = {b: v.b};
  if (v.a !== undefined) w.a = v.a;
  return w;
}
const t: T = {b: 1};
t.a = null;
console.log(JSON.stringify(encode(t))); // node: {"b":1,"a":null}
// scriptc binary: {"a":null,"b":1}
