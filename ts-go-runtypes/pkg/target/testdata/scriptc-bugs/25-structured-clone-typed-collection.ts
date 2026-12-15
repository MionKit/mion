// scriptc 0.5.1 bug 25: `structuredClone` of a typed Set or Map of objects repeats its first element.
//
// The build passes, also with `--strict`, but the copies hold the first element in every slot: the binary prints
// `a,a` twice. An array of the same objects copies correctly.
//
// Expected: the binary prints `a,b`, `a,b` and `a,b`, as Node does.

interface Small {
  p1: string;
}
const s: Set<Small> = new Set<Small>([{p1: 'a'}, {p1: 'b'}]);
console.log([...structuredClone(s)].map((e) => e.p1).join(','));
const m: Map<string, Small> = new Map<string, Small>([['x', {p1: 'a'}], ['y', {p1: 'b'}]]);
console.log([...structuredClone(m).values()].map((e) => e.p1).join(','));
const a: Small[] = [{p1: 'a'}, {p1: 'b'}];
console.log(structuredClone(a).map((e) => e.p1).join(','));
