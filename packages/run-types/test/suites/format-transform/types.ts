/** One rewrite case: the function for live values and the parse of the same type, over the same pairs. **/
export interface FormatTransformCase {
  title: string;
  formatTransform: () => (value: unknown) => unknown;
  /** Left out where the strict scriptc target cannot build it. */
  parse?: () => (value: unknown) => unknown;
  /** `wire` is the JSON form of `input`, when it is another one. */
  getCases: () => Array<{input: unknown; expected: unknown; wire?: unknown}>;
}
