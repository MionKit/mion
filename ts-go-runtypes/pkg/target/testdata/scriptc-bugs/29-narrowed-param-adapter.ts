// scriptc 0.5.1 bug 29: A function value stored under a call signature with a narrower parameter runs dynamic.
//
// `scriptc build --strict --tier static-only` fails with SC6107 on `fn.adapt...impl` at `makeCheck`: the factory
// returns `(sample?: unknown) => ...`, and storing it as `MakeCheck`, whose parameter is `number`, makes scriptc
// wrap it in an adapter compiled to the dynamic tier. No cast is involved; required parameters fail the same way.
//
// Expected: the strict build passes and the binary prints `pass`, as Node does.

interface MakeCheck {
  (sample?: number): (value: unknown) => boolean;
}

function makeFactory(check: (value: unknown) => boolean): (sample?: unknown) => (value: unknown) => boolean {
  return (_sample) => check;
}

const makeCheck: MakeCheck = makeFactory((value) => value !== null);

const isSet = makeCheck(0);
console.log(isSet(1) ? 'pass' : 'fail');
