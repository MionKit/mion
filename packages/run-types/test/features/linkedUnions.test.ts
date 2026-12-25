// Unions of models that link to each other: they compile, and what one writes the other reads back.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createJsonParseFn, getRunTypeId} from '@mionjs/run-types';

interface User {
  id: string;
  createdAt: Date;
  team: Team | null;
  post: Post | null;
  note: Note | null;
  file: File | null;
}
interface Team {
  id: string;
  createdAt: Date;
  user: User | null;
  post: Post | null;
  note: Note | null;
  file: File | null;
}
interface Post {
  id: string;
  createdAt: Date;
  user: User | null;
  team: Team | null;
  note: Note | null;
  file: File | null;
}
interface Note {
  id: string;
  createdAt: Date;
  user: User | null;
  team: Team | null;
  post: Post | null;
  file: File | null;
}
interface File {
  id: string;
  createdAt: Date;
  user: User | null;
  team: Team | null;
  post: Post | null;
  note: Note | null;
}

const createdAt = new Date('2026-01-02T03:04:05.000Z');
const file: File = {id: 'file', createdAt, user: null, team: null, post: null, note: null};
const post: Post = {id: 'post', createdAt, user: null, team: null, note: null, file};
const note: Note = {id: 'note', createdAt, user: null, team: null, post, file: null};
const team: Team = {id: 'team', createdAt, user: null, post, note, file};
const user: User = {id: 'user', createdAt, team, post: null, note, file: null};

type Tree = {a: Leaf} | {a?: Tree};
type Leaf = {a?: Leaf} | number | {a?: Leaf; b?: Date[]} | null | boolean | {a?: Tree};

const leaves: Leaf[] = [null, 1, true, {}, {b: [createdAt]}];
const grow = (values: Leaf[]): Leaf[] => values.flatMap((value) => [{a: value}, {a: value, b: [createdAt]}] as Leaf[]);
const deeper = grow(leaves);
const leafValues: Leaf[] = [...leaves, ...deeper, ...grow(deeper)];
const treeValues: Tree[] = leafValues.map((a) => ({a}));

describe('unions of types that link to each other', () => {
  it('five linked models: same id both ways, and a round trip in every strategy', () => {
    expect(getRunTypeId<User>()).toBe(getRunTypeId(user));
    const clone = createJsonDecoderFn<User>()(createJsonEncoderFn<User>()(user) as string);
    const mutate = createJsonDecoderFn<User>(undefined, {strategy: 'mutate'})(
      createJsonEncoderFn<User>(undefined, {strategy: 'mutate'})(structuredClone(user)) as string
    );
    const compact = createJsonDecoderFn<User>(undefined, {strategy: 'compact'})(
      createJsonEncoderFn<User>(undefined, {strategy: 'compact'})(user) as string
    );
    expect([clone, mutate, compact]).toEqual([user, user, user]);
    const parsed = createJsonParseFn<User>()(createJsonEncoderFn<User>()(user) as string);
    const parsedCompact = createJsonParseFn<User>(undefined, {strategy: 'compact'})(
      createJsonEncoderFn<User>(undefined, {strategy: 'compact'})(user) as string
    );
    expect([parsed, parsedCompact]).toEqual([user, user]);
  });

  it('two unions that decide each other: compact reads back every value', () => {
    const encodeTree = createJsonEncoderFn<Tree>(undefined, {strategy: 'compact'});
    const decodeTree = createJsonDecoderFn<Tree>(undefined, {strategy: 'compact'});
    const encodeLeaf = createJsonEncoderFn<Leaf>(undefined, {strategy: 'compact'});
    const decodeLeaf = createJsonDecoderFn<Leaf>(undefined, {strategy: 'compact'});
    expect(treeValues.map((value) => decodeTree(encodeTree(value) as string))).toEqual(treeValues);
    expect(leafValues.map((value) => decodeLeaf(encodeLeaf(value) as string))).toEqual(leafValues);
    const parseTree = createJsonParseFn<Tree>(undefined, {strategy: 'compact'});
    expect(treeValues.map((value) => parseTree(encodeTree(value) as string))).toEqual(treeValues);
  });
});
