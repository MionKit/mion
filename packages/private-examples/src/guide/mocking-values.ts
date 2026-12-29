import {createMockDataFn} from '@mionjs/run-types/mocking';

type User = {
  name: string;
  age: number;
  nick?: string;
  tags: string[];
  address: {zip: string; city: string};
};

// start-values
const mockUser = createMockDataFn<User>(undefined, {
  values: {
    name: ({generate}) => generate('firstName'),
    age: {min: 18, max: 99},
    nick: () => undefined, // left out
    tags: {length: 2, items: () => 'admin'},
    address: {zip: () => '28001'}, // city stays random
  },
});

const user = mockUser(); // {name: 'Ada', age: 42, tags: ['admin', 'admin'], …}
const bob = mockUser({values: {name: () => 'Bob'}}); // replaces all the values above
// end-values

export {mockUser, user, bob};
