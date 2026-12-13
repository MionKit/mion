import {createValidateFn} from '@mionjs/run-types';

// The lint transport test's known diagnostic: `onClick` drops with a validate-* Info, shown by the `mion/info` rule.
export interface WithHandler {
  name: string;
  onClick: () => void;
}

// onlyDataTypes reports onClick; this caveat keeps it on purpose.
// @mion-expect-error data-only-types-non-data
export const isWithHandler = createValidateFn<WithHandler>();
