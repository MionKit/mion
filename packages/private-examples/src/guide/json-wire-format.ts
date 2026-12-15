import {createJsonEncoderFn} from '@mionjs/run-types';

// start-types
interface Meetup {
  id: bigint;
  startsAt: Date;
  guests: Map<string, number>;
  tags: Set<string>;
  site: URL;
  slot: [string, string?];
  stops: [string, ...number[]];
  note?: string;
}

const encodeMeetup = createJsonEncoderFn<Meetup>();

encodeMeetup({
  id: 42n,
  startsAt: new Date('2024-05-01T10:00:00.000Z'),
  guests: new Map([['ana', 2]]),
  tags: new Set(['work']),
  site: new URL('https://example.com/meetup'),
  slot: ['am'],
  stops: ['north', 1, 2],
});
// {"id":"42","startsAt":"2024-05-01T10:00:00.000Z","guests":[["ana",2]],"tags":["work"],"site":"https://example.com/meetup","slot":["am",0],"stops":["north",[1,2]]}
// end-types

// start-unions
interface Setting {
  level: number | null; // plain JSON: written as it is
  due: Date | null; // a string or null: the kind of JSON tells them apart
  expires: Date | string; // both strings: the index picks the member to rebuild
}

const encodeSetting = createJsonEncoderFn<Setting>();

encodeSetting({
  level: null,
  due: new Date('2024-05-01T10:00:00.000Z'),
  expires: new Date('2024-05-01T10:00:00.000Z'),
});
// {"level":null,"due":"2024-05-01T10:00:00.000Z","expires":[1,"2024-05-01T10:00:00.000Z"]}

encodeSetting({level: 3, due: null, expires: 'never'});
// {"level":3,"due":null,"expires":[0,"never"]}
// end-unions
