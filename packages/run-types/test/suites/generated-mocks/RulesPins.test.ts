import {describe, expect, it} from 'vitest';
import {CONTAINS} from './Contains.ts';
import {KEY_RULES} from './KeyRules.ts';
import {RULE_PINS, VALIDATED_PINS} from '../../util/mockRulePins.ts';
import {redrawPinOf} from '../../util/mockRedrawPins.ts';

describe('the seeded values of contains, patternProperties and propertyNames', () => {
  for (const cases of [CONTAINS, KEY_RULES]) {
    for (const [name, testCase] of Object.entries(cases)) {
      it(testCase.title, () => expect(redrawPinOf(testCase)).toBe(RULE_PINS[name] ?? VALIDATED_PINS[name]));
    }
  }
});
