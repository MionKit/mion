// scriptc 0.5.1 bug 27: A function value whose return type widens to a union compiles to the dynamic tier.
//
// `scriptc build --strict --tier static-only` fails with SC6107 on `fn.adapt...impl`: storing a `() => Decode<number>`
// where a `() => Decode<number | null>` is expected wraps it in an adapter that runs dynamic.
//
// Expected: the strict build passes and the binary prints `4`, as Node does.

type Decode<T> = (text: string) => T;
interface Case<D> {
  decoder: () => Decode<D>;
}
function makeDecoder(): Decode<number> {
  return (text: string): number => Number(text);
}
const c: Case<number | null> = {decoder: () => makeDecoder()};
console.log(c.decoder()('4'));
