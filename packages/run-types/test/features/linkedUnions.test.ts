// Unions of models that link to each other: they compile, and what one writes the other reads back.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';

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

// Optional and nullable: the union has no type of its own in the program, so nothing else tells it is met twice.
interface Author {
  id: string;
  book?: Book | null;
  shop?: Shop | null;
}
interface Book {
  id: string;
  author?: Author | null;
  shop?: Shop | null;
}
interface Shop {
  id: string;
  author?: Author | null;
  book?: Book | null;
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
    const clone = createJsonDecoderFn<User>()(createJsonEncoderFn<User>()(user)!);
    const mutate = createJsonDecoderFn<User>(undefined, {strategy: 'mutate'})(
      createJsonEncoderFn<User>(undefined, {strategy: 'mutate'})(structuredClone(user))!
    );
    const compact = createJsonDecoderFn<User>(undefined, {strategy: 'compact'})(
      createJsonEncoderFn<User>(undefined, {strategy: 'compact'})(user)!
    );
    expect([clone, mutate, compact]).toEqual([user, user, user]);
  });

  it('two unions that decide each other: compact reads back every value', () => {
    const encodeTree = createJsonEncoderFn<Tree>(undefined, {strategy: 'compact'});
    const decodeTree = createJsonDecoderFn<Tree>(undefined, {strategy: 'compact'});
    const encodeLeaf = createJsonEncoderFn<Leaf>(undefined, {strategy: 'compact'});
    const decodeLeaf = createJsonDecoderFn<Leaf>(undefined, {strategy: 'compact'});
    expect(treeValues.map((value) => decodeTree(encodeTree(value)!))).toEqual(treeValues);
    expect(leafValues.map((value) => decodeLeaf(encodeLeaf(value)!))).toEqual(leafValues);
  });

  it('rejectCircularRefs finds a loop that never goes back to the root type', () => {
    const book: Book = {id: 'book'};
    book.shop = {id: 'shop', book};
    const author: Author = {id: 'author', book};
    expect(createValidateFn<Author>(undefined, {rejectCircularRefs: true})(author)).toBe(false);
    expect(createValidateFn(author, {rejectCircularRefs: true})(author)).toBe(false);
    expect(createValidateFn<Author>(undefined, {rejectCircularRefs: true})({id: 'author', book: {id: 'book'}})).toBe(true);
    expect(() => createJsonEncoderFn<Author>(undefined, {rejectCircularRefs: true})(author)).toThrow(/circular/i);
  });
});
