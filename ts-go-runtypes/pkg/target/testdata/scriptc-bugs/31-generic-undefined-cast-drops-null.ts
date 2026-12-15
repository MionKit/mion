// scriptc 0.5.1 bug 31: Inside a generic, a checked conversion to `undefined` or `void` turns `null` into `undefined`.
//
// `withInput<undefined>(null, ...)` should either refuse `null` with a `TypeError` or hand it over as `null`. The
// strict binary hands over `undefined`, so a typed `undefined` validator then accepts the `null` it should refuse.
// Outside a generic the same conversion behaves. `withInput<void>` fails the same way.
//
// Expected: the binary prints `pass`, as Node does.

function untyped(value: unknown): any {
  return value;
}
function withInput<I>(sample: unknown, use: (input: I) => void): boolean {
  let input: I;
  try {
    input = untyped(sample);
  } catch (err) {
    if (err instanceof TypeError) return false;
    throw err;
  }
  use(input);
  return true;
}
let seenNull = false;
const converted = withInput<undefined>(null, (input) => {
  seenNull = input === null;
});
console.log(!converted || seenNull ? 'pass' : 'fail');
