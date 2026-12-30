/** True in a scriptc program: only there a wrong cast throws. */
export function runsNatively(): boolean {
  const value: unknown = 1;
  try {
    return (value as string).length < 0;
  } catch {
    return true;
  }
}
