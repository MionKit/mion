// scriptc 0.5.1 bug 4: A typed `JSON.parse` or cast never checks a spread tuple.
//
// `JSON.parse(s) as W` checks every other slot's shape and throws a `TypeError` on a mismatch. A tuple with a rest
// member is accepted as is: an object, or items of the wrong kind. Code that reads it later fails far from the cause
// (`expected Date at $, got number` in mion's clone decoder).
//
// Expected: a `TypeError` like every other slot (`expected array at $.rest, got object`).

type W = {rest: [string, ...number[]]};
const w = JSON.parse('{"rest":{"length":3}}') as W; // binary: no TypeError
console.log(Array.isArray(w.rest as unknown)); // binary: false
const v = JSON.parse('{"rest":["a","b"]}') as W; // binary: no TypeError
console.log(typeof (v.rest[1] as unknown)); // binary: string, in a slot typed number
