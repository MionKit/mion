// scriptc 0.5.1 bug 5: A mapped type over a generic parameter does not compile inside the generic body.
//
// `scriptc build --strict --tier static-only x.ts` fails. Node runs it fine, and so does a plain `scriptc build` (it
// only warns `SC6104`). Instantiated with `<Point>`, `Shape<T>` is the record `{x: number}`, which compiles anywhere
// else.

type Shape<T> = {[K in keyof T]: T[K]};
type Handler<T> = {serialize?: (instance: T) => Shape<T>; deserialize?: (data: Shape<T>) => T};
const store = new Map<unknown, unknown>();
function register<T>(cls: new () => T, handler?: Handler<T>): void;
function register<T>(cls: new () => T, handler: {deserialize: (data: Shape<T>) => T}): void;
function register<T>(cls: new () => T, handler?: Handler<T>): void {
  store.set(cls, handler?.deserialize as ((data: Shape<T>) => T) | undefined);
}
class Point {
  x = 0;
}
register(Point, {deserialize: (data) => Object.assign(new Point(), {x: data.x})});
console.log(store.size);
// error SC2009: values of type '((data: Shape<T>) => T) | undefined' cannot be compiled: ... its parameter 'data'
// has type 'Shape<T>', which does not compile (instantiating 'register' with <Point>)
