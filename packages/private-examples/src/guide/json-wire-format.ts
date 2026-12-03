import {createJsonEncoderFn} from '@mionjs/run-types';

// start-types
interface Meetup {
  id: bigint;
  startsAt: Date;
  guests: Map<string, number>;
  tags: Set<string>;
  site: URL;
  slot: [string, string?];
  note?: string;
}

const encodeMeetup = createJsonEncoderFn<Meetup>();

encodeMeetup({
  id: 42n,
  startsAt: new Date('2024-05-01T10:00:00.000Z'),
  guests: new Map([['ana', 2]]),
  tags: new Set(['work']),
  site: new URL('https://example.com/meetup'),
  slot: ['am', undefined],
});
// {"id":"42","startsAt":"2024-05-01T10:00:00.000Z","guests":[["ana",2]],"tags":["work"],"site":"https://example.com/meetup","slot":["am",null]}
// end-types

// start-unions
interface Setting {
  level: number | null; // every member is plain JSON
  expires: Date | string; // Date is not plain JSON
  owner: string | undefined; // a required undefined is not either
  target: {team: string} | {user: string} | Date; // object members share index -1
}

const encodeSetting = createJsonEncoderFn<Setting>();

encodeSetting({
  level: null,
  expires: new Date('2024-05-01T10:00:00.000Z'),
  owner: undefined,
  target: {team: 'core'},
});
// {"level":null,"expires":[1,"2024-05-01T10:00:00.000Z"],"owner":[0,null],"target":[-1,{"team":"core"}]}

encodeSetting({
  level: 3,
  expires: 'never',
  owner: 'ana',
  target: new Date('2024-05-01T10:00:00.000Z'),
});
// {"level":3,"expires":[0,"never"],"owner":[1,"ana"],"target":[2,"2024-05-01T10:00:00.000Z"]}
// end-unions
