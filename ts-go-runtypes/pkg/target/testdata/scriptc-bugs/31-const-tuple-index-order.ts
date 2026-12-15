// scriptc 0.5.1 bug 31: An `as const` list of 11+ items read by a variable index returns the wrong item.
//
// The items come back in the order of their positions sorted as text (0, 1, 10, 2, 3, ...), so `LIST[2]`
// returns `LIST[10]`. A constant index, a list of up to 10 items, or the same list typed `readonly string[]` reads
// correctly. Booleans scramble the same way.
//
// Expected: the build prints `c,d,k`, as Node does; it prints `k,c,j`.

const LIST = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j', 'k'] as const;
function at(index: number): string {
  return LIST[index];
}
console.log([at(2), at(3), at(10)].join(','));
