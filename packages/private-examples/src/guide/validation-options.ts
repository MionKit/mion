import {createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

type Flag = {kind: 'on' | 'off'; values: number[]};
type Account = {
  email: TF.Email;
  age: TF.Number<{integer: true; min: 0; max: 120}>;
};

// start-options
// accepts NaN and Infinity
const isFlagTypeofNumbers = createValidateFn<Flag>(undefined, {
  numberMode: 'typeof',
});

// checks RunTypes metadata only on an already-typed Account: (value: Account) => boolean
const hasValidAccountMeta = createValidateFn<Account>(undefined, {
  typedInput: true,
});
// end-options

export {hasValidAccountMeta, isFlagTypeofNumbers};
