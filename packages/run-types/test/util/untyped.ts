/** The one way a test passes a mistyped value: via `any`, never `as unknown as T`, so a native typed slot checks it.
 *  Call it once where the fixture is built, never inside a measured call. **/
export function untyped(value: unknown): any {
  return value;
}

/** Only a native build checks the conversion: a wrong-shaped sample throws `TypeError` there and this returns false. **/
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
