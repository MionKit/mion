// scriptc 0.5.1 bug 28: A generic bound with `undefined` that calls an optional callback member runs dynamic.
//
// `scriptc build --strict --tier static-only` fails with SC6107 on `fn.adapt...impl` at the `run` closure: with
// `T = undefined`, the optional `verify?: (out: T, input: T) => void` member makes the closure go through an
// adapter compiled to the dynamic tier. The same program with `T = number` passes.
//
// Expected: the strict build passes and the binary prints `undefined true`, as Node does.

type Copy<T> = (v: T) => T;
interface Case<T> {
  title: string;
  clone: () => Copy<T>;
  values: T[];
  verify?: (out: T, input: T) => void;
}
interface CaseRun {
  title: string;
  run: () => void;
}
function makeCopy<T>(): Copy<T> {
  return (v: T): T => v;
}
function check<T>(c: Case<T>): void {
  const copy = c.clone();
  for (const v of c.values) {
    const out = copy(v);
    console.log(c.title, out === v);
    c.verify?.(out, v);
  }
}
function defineCase<T>(c: Case<T>): CaseRun {
  return {title: c.title, run: () => check<T>(c)};
}
const run = defineCase<undefined>({title: 'undefined', clone: () => makeCopy<undefined>(), values: [undefined]});
run.run();
