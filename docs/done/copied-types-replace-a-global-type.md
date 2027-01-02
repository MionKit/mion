---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-27
---

# A copied type replaces a global of the same name

## Size

`medium`: one area (the step that copies types into a pure function's typed module), but names must be known before
the first copy is written, which is a new pass over the types.

Final size: `medium`, as planned.

## Order

After the breaking release (owner, 2026-12-31). Build the two todos on copied types in a pure function's module
together: same code.

## Intent

A TypeScript build (`emitMode: 'ts'`) copies the types a pure function names into its generated module. A copy must
mean the same there as in the module it came from. Today a copied type can take the name of a global such as `Date`,
and every other copied type that uses the real `Date` then reads the copy.

## Context

Reproduced on `main`, 2026-12-27:

```ts
// names.ts
export type Date = string;

// stamp.ts
export interface Stamp {at: Date} // the real Date

// main.ts
import type {Date as DateText} from './names.ts';
import type {Stamp} from './stamp.ts';
export const isLater = registerPureFn((text: DateText, stamp: Stamp): boolean => stamp.at.getTime() > text.length);
```

The generated module:

```ts
type Date = string;
interface Stamp {at: Date} // now a string
return (text: Date, stamp: Stamp): boolean => stamp.at.getTime() > text.length;
// error TS2339: Property 'getTime' does not exist on type 'string'.
```

With `String(stamp.at) === text` as the body nothing fails: `at` is silently typed `string`.

What works and what does not:

| Where the real `Date` is used                                  | Result                               |
| -------------------------------------------------------------- | ------------------------------------ |
| In the function itself, `(text: DateText, at: Date)`           | Right: the copy is named `Date_1`    |
| In a copied type, written before the copy of `type Date`       | Right: the copy is named `Date_1`    |
| In a copied type, written after the copy of `type Date`        | **Wrong**: it reads the copy         |

So the order of two parameters decides: `(stamp: Stamp, text: DateText)` is right, the reverse is wrong.

Cause: a copy keeps its own name unless that name is taken. The names the function itself uses are reserved before
any copy is made. The names the copied types use are only reserved when each one is written, too late for a copy
that already took the name.

The same cause breaks a copied type whose type parameter has the name of another copy. No global is involved:

```ts
// item.ts
export interface Item {id: number}
// box.ts
import type {Item as Thing} from './item.ts';
export interface Box<Item> {free: Item; thing: Thing}

// generated for (one: Item, box: Box<string>): boolean => box.thing.id === one.id
interface Item {id: number}
interface Box<Item> {free: Item; thing: Item} // thing is now the type parameter
// error TS2339: Property 'id' does not exist on type 'string'.
```

Only the types are wrong: the JavaScript that runs is the same. The case is rare, since it needs a type that shares a
name with a global or a type parameter.

Options:

1. **Reserve first (recommended).** Walk every type that will be copied, reserve each name it keeps as written
   (globals and type parameters), then name and write the copies. This is what already happens for the function itself.
   Built without the walk: see the plan at the end.
2. **Never give a copy the name of any global.** Rejected: with the DOM types loaded, `Node`, `Request`, `Event` and
   many more are globals, so ordinary types get renamed with no clash, and the output changes with the `lib` setting.
3. **Always add a suffix to copies.** Rejected: every name in the output changes and it reads worse.

Owner, 2026-12-31: option 1.

## Direction

Option 1. The implementer plans the details. A fix must keep:

- Names as written where nothing collides. The output changes only for the cases above.
- One name per copied type across the whole module, self-references and types that name each other included.
- The rule for which types can be copied at all, and the count of copied types.
- The pure function's id: it depends on the JavaScript body only.

## Limits

A copy that does collide still gets a suffix, `Date_1`, in the generated module. It also gets one when another copied
type has a type parameter of that name and reads it, as `Box<Item>` does beside a copied `Item`.

## Docs

Docs: none, because the documented behavior is what the fix restores.

## Done when

- Both examples above generate a module that typechecks, with the parameters in either order.
- A test pins the silent case: `at` stays the real `Date`.
- A test pins that names stay as written where nothing collides.
- The Go and compile suites pass, and existing generated output is unchanged where no name collides.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: write, note, write again (approved 2027-01-02)

One PR with the lost constraint and the unused imports, one commit each.

Instead of a first walk that guesses which types will be copied, the copies are written. When a name the text keeps
as written (a global or a type parameter) turns out to be held by a copy, the name is noted as reserved and everything
is written again from a clean state. It stops at the first round that notes nothing.

- **It ends.** The notes only grow, and each one is a name the sources hold.
- **No dead work.** Without a clash there is one round, the same work as before.
- **Order does not matter.** Both parameter orders give `Date_1`, and a build gives the same bytes again with the files
  listed in reverse.

Changed: `typeCopier` and its caller in `pkg/cachegen/purefunctions/typedtext.go`. The type copier is the only place
that names a copy.

Tests: the two examples in both orders, the silent `String(stamp.at) === text` case, a name clash through each kind of
type parameter (Go), and the examples compiled and type checked (`compile-cli-ts.test.ts`).
