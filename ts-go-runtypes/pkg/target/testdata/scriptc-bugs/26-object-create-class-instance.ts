// scriptc 0.5.1 bug 26: An object made by `Object.create` from a class prototype is refused as an instance of it.
//
// The plain build passes, but the binary throws `TypeError: expected Point at $, got object` where `rebuild`
// returns: the typed return checks the class nominally and does not accept the prototype-made object.
//
// Expected: the binary prints `true 6`, as Node does.

class Point {
  x = 0;
  norm(): number {
    return this.x * 2;
  }
}
function rebuild(v: Point): Point {
  const out = Object.create(Object.getPrototypeOf(v)) as Point;
  out.x = v.x;
  return out;
}
const p = new Point();
p.x = 3;
const copy = rebuild(p);
console.log(copy instanceof Point, copy.norm());
