import {createJsonDecoderFn, createJsonEncoderFn} from '@mionjs/run-types';

interface Account {
  id: string;
  balance: number;
  describe(): string; // a method, so it is left out
}

// onlyDataTypes reports the method: these calls mean to skip it
// @mion-expect-error data-only-types-non-data
const encodeAccount = createJsonEncoderFn<Account>();
// @mion-expect-error data-only-types-non-data
const decodeAccount = createJsonDecoderFn<Account>();

const account: Account = {id: 'a1', balance: 10, describe: () => 'a1: 10'};
const json = encodeAccount(account) as string; // {"id":"a1","balance":10}

const decoded = decodeAccount(json);
// decoded type is {id: string; balance: number}, with no describe()

export {decoded};
