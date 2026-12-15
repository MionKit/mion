// scriptc 0.5.1 bug 30: A computed-key write on an untyped object makes every class method call dynamic.
//
// `scriptc build --strict --tier static-only` fails with SC6107 listing `Foo.twice` and `method.receiver:Foo`:
// "an instance of `Foo` flows into untyped code", though no `Foo` ever reaches `write`. Without `write` the build is
// clean. An index write, `Object.assign`, `Reflect.set` and `Object.defineProperty` all trigger it.
//
// Expected: the strict build passes and the binary prints `pass`, as Node does.

class Foo {
  private n = 2;
  get2(): number {
    return this.n;
  }
  twice(): number {
    return this.get2() * 2;
  }
}

function write(target: unknown, key: string, value: unknown): void {
  (target as Record<string, unknown>)[key] = value;
}

const plain = {a: 1};
write(plain, 'a', 2);
console.log(new Foo().twice() === 4 && plain.a === 2 ? 'pass' : 'fail');
