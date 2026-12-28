// scriptc 0.5.1 bug 34: A `Promise<string>` can reject with an `Error` only.
//
// JavaScript rejects with any value. A `Promise<unknown>` takes one.
//
// Expected: the build prints `no`, as Node does; it throws `expected Error at $, got string`.

const later = new Promise<string>((_resolve, reject) => {
  const reason: unknown = 'no';
  reject(reason);
});
later.catch((reason: unknown) => console.log(String(reason)));
