/** The one way a test hands over a value that does not match its declared type: bad input, undeclared keys, `null`
 *  where the type has none. It goes through `any`, never `as unknown as T`: the value stays untyped until it meets a
 *  typed slot, where a native build checks it (a mismatch throws `TypeError` there). Call it once, where the fixture
 *  is built, never inside a measured call. **/
export function untyped(value: unknown): any {
  return value;
}
