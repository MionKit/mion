// scriptc 0.6.1 bug 37: An object with declared keys lists an added integer-like key after them.
//
// JavaScript lists `0`, `1`, … first, whatever the order they were added in. A pure record does so under scriptc too.
//
// Expected: `0,1,n`, as in Node; the build prints `n,0,1`.

const declared: {n: string} = {n: 'x'};
const added: {[key: number]: string} = {};
for (let index = 0; index < 2; index++) added[index] = 'y';
const both: {n: string; [key: number]: string} = {...declared, ...added};
console.log(Object.keys(both).join());
