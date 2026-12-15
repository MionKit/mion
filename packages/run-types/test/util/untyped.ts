/** The one way a test hands over a value that does not match its declared type: bad input, undeclared keys, `null`
 *  where the type has none. It goes through `any`, never `as unknown as T`: the value stays untyped until it meets a
 *  typed slot, where a native build checks it (a mismatch throws `TypeError` there). Call it once, where the fixture
 *  is built, never inside a measured call. **/
export function untyped(value: unknown): any {
  return value;
}

/** Hands `sample` to `use` as a typed input, converted once. Only a native build with a typed input checks that
 *  conversion: a wrong-shaped sample throws `TypeError` there, so it counts as refused and this returns false. **/
export function withInput<I>(sample: unknown, use: (input: I) => void): boolean {
  let input: I;
  try {
    input = untyped(sample);
  } catch (err) {
    if (err instanceof TypeError) return false;
    throw err;
  }
  use(input);
  return true;
}
