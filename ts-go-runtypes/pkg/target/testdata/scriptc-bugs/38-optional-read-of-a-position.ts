// scriptc 0.5.1 bug 38: An optional read of a position, `value?.[0]`, crashes the compiler when `value` is a union
// that a `typeof` test narrowed.
//
// error SC9001: internal compiler error: recordGet receiver: expected record, got union
//
// The plain test `value ? value[0] : undefined` compiles.
//
// Expected: `number`, as in Node.

type Slots = {0?: number; 1?: string};

function first(value?: (() => string) | Slots): string {
  if (typeof value === 'function') return value();
  return typeof value?.[0];
}

console.log(first({0: 1}));
