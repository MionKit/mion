// scriptc 0.5.1 bug 38: A `typeof` test does not narrow a union for every read. An optional read with a position or a
// quoted name, `value?.[0]` or `value?.['b-c']`, crashes the compiler; `value?.a` compiles.
//
// error SC9001: internal compiler error: recordGet receiver: expected record, got union
//
// A constant of the narrowed type compiles: `const slots: Slots | undefined = value`.
//
// Expected: `numberundefined`, as in Node.

type Slots = {0?: number; 'b-c'?: string};

function first(value?: (() => string) | Slots): string {
  if (typeof value === 'function') return value();
  return typeof value?.[0] + typeof value?.['b-c'];
}

console.log(first({0: 1}));
