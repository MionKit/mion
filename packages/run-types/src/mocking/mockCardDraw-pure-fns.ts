// Apart from the other format draws: `mockRandom.ts` imports those, and the card table brings the format types with it.

import {registerPureFnFactory} from '../runtypes/pureFn.ts';
import {mockCardNumberId} from '../runtypes/pure-fn-ids.generated.ts';
import {cardNetworkRules, luhnCheckDigit} from '../formats/string/credit-card-pure-fns.ts';
import type {CardNetworkRules} from '../formats/string/credit-card-pure-fns.ts';
import type {RTUtils} from '../runtypes/rtUtils.ts';
import {mockInt} from './mockDraw-pure-fns.ts';
import type {NumberDraw} from './mockDraw-pure-fns.ts';
import type {MockRandom} from './mockRandom.ts';

export type CardNumberDraw = (random: MockRandom, networks: readonly string[] | undefined, testCards?: boolean) => string;

/** Always plain digits: a number with no separator is valid whether or not the format declares any. The network table and
 *  the check digit are the format's own, so a mock cannot drift into cards its format rejects. **/
export const mockCardNumber = registerPureFnFactory(function (utl: RTUtils) {
  const int = utl.getPureFn(mockInt) as NumberDraw;
  const rules = (utl.getPureFn(cardNetworkRules) as () => CardNetworkRules)();
  const checkDigit = utl.getPureFn(luhnCheckDigit) as (body: string) => string;
  // The published gateway sandbox numbers: a gateway sandbox accepts nothing else.
  const TEST_CARDS: Record<string, readonly string[]> = {
    visa: ['4111111111111111', '4012888888881881', '4222222222222'],
    mastercard: ['5555555555554444', '5105105105105100', '2223003122003222'],
    amex: ['378282246310005', '371449635398431', '378734493671000'],
    discover: ['6011111111111117', '6011000990139424'],
    jcb: ['3530111333300000', '3566002020360505'],
    diners: ['30569309025904', '38520000023237'],
    unionpay: ['6200000000000005'],
    maestro: ['6759649826438453', '6304000000000000'],
  };
  return function _mock_card_number(random: MockRandom, networks: readonly string[] | undefined, testCards?: boolean): string {
    // No network named still draws a real one: a made-up prefix is a number no issuer could have handed out.
    const from = networks && networks.length > 0 ? networks : Object.keys(rules);
    const network = from[int(random, 0, from.length - 1)]!;
    if (testCards) {
      const cards = TEST_CARDS[network]!;
      return cards[int(random, 0, cards.length - 1)]!;
    }
    const rule = rules[network]!;
    const [low, high] = rule.prefixes[int(random, 0, rule.prefixes.length - 1)]!;
    const prefix = String(int(random, Number(low), Number(high))).padStart(low.length, '0');
    const length = rule.lengths[int(random, 0, rule.lengths.length - 1)]!;
    let body = prefix.slice(0, length - 1);
    while (body.length < length - 1) body += String(int(random, 0, 9));
    return body + checkDigit(body);
  };
}, mockCardNumberId);
