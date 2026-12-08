import {createJsonParseFn, createParseFn} from '@mionjs/run-types';

type Event = {id: number; at: Date};

// start-parse-options
// reject any property your type does not declare
const parseStrict = createJsonParseFn<Event>(undefined, {checkUnknowns: true});

// convert in place and keep undeclared properties
const parseInPlace = createParseFn<Event>(undefined, {strategy: 'mutate'});

// read positional arrays written by the compact encoder
const parseCompact = createJsonParseFn<Event>(undefined, {strategy: 'compact'});
// end-parse-options

export {parseStrict, parseInPlace, parseCompact};
