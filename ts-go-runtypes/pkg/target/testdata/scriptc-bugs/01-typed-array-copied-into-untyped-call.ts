// scriptc 0.5.1 bug 1: A typed array passed to an untyped function is silently copied.
//
// A typed function value read from an `any` holder runs behind a checked wrapper. The wrapper copies typed array
// arguments, so the callee's writes never reach the caller's array. `--strict` reports only SC6107 (dynamic tier);
// there is no SC6001 (copying conversion) or SC6007 at the call.
//
// Expected: the binary prints 1, or the build reports the copy (SC6001 at least, an error under `--strict`).

const holder: any = {fn: (list: any) => { list.push(1); }};
const typed = holder as {fn: (list: number[]) => void};
const list: number[] = [];
typed.fn(list);
console.log(list.length); // node: 1, scriptc binary: 0
