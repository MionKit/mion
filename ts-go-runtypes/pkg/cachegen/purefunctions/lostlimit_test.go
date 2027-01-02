package purefunctions

import (
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/tspath"
)

const lostLimitTypes = `
declare const brand: unique symbol;
export class Failure { type = 'x' }
export class Box<V> { value?: V }
export class List extends Array<string> {}
export enum Kind { A = 'a', B = 'b' }
export type UserId = string & {readonly [brand]: 'UserId'};
export type AnyFailure = Failure;
type NeedsType<E extends {type: string}> = E;
type Both<A extends Failure, B extends A> = [A, B];
export type KindOf<E extends Failure> = E['type'];
export type Aliased<E extends AnyFailure, T extends E['type']> = E extends any ? (T extends E['type'] ? E : never) : never;
export type Imported<E extends import('./types.ts').AnyFailure> = (E)['type'];
export type InUnion<E extends Failure | {type: 1}> = E['type'];
export type InBoth<E extends Failure & {a: 1}> = E['type'];
export type LengthOf<E extends UserId> = E['length'];
export type AtFixed<E extends Failure, K extends 'type'> = E[K];
export type Passes<E extends Failure> = NeedsType<E>;
export type PassesImported<E extends Kind> = import('./keys.ts').Keyed<E>;
export type ToGlobal<E extends Kind> = Record<E, number>;
export interface Based<E extends Kind> extends Record<E, number> {}
export type InText<E extends Kind> = ` + "`x-${E}`" + `;
export type AsKeys<E extends Kind> = {[K in E]: number};
export type Spread<E extends List> = [...E];
export type SpreadNamed<E extends List> = [...rest: E];
export type RestParam<E extends List> = (...args: E) => void;
export type Narrowed<E> = E extends Failure ? E['type'] : never;
export type Unbox<T> = T extends Box<infer U> ? U : never;
export type OfFn = <E extends Failure>(value: E) => E['type'];
export interface OverBroken<E extends Failure> extends KeepsType<E> { more: 1 }
interface KeepsType<E extends Failure> { kind: E['type'] }
export type Mapped<E extends Failure> = {[K in keyof E]: E[K]};
export type AtKey<E extends Failure, K extends keyof E> = E[K];
export type AllValues<E extends Failure> = E[keyof E];
export type NarrowedAgain<E extends Failure> = E extends {type: string} ? E['type'] : never;
export type PassesNarrowed<E> = E extends Failure ? (E extends {type: string} ? NeedsType<E> : 0) : 0;
export type SameLimit<E extends Failure> = Both<E, E>;
export type Boxed<E extends Failure> = Array<E>[0];
export type InferUnread<T> = T extends Box<infer _U> ? 1 : 0;
export type InferInside<T> = T extends Box<T extends (infer U)[] ? U : 0> ? 1 : 0;
export type InferLimited<T> = T extends NeedsType<infer U> ? U['type'] : 0;
export type Picked<E extends Failure> = Pick<E, 'type'>;
export type Looked<K extends UserId> = {[key: string]: number}[K];
export type InTuple<E> = [E] extends [Failure] ? E['type'] : never;
export type ByCheckedKey<E extends Failure, K> = K extends 'type' ? E[K] : never;
export type PicksOwn<E extends Failure, K extends keyof E> = Pick<E, K>;
export type PicksNone<E extends Failure> = Pick<E, never>;
export type ChecksKey<E extends Failure, K extends string> = K extends keyof E ? E[K] : never;
export type TupleAgain<E extends Failure> = [E] extends [{type: string}] ? E['type'] : never;
export type WithUnknown<E extends unknown & {type: string}> = [E['type'], Failure];
export type Chained<A extends Failure, B extends A> = B['type'];
export type Renamed<T, E extends Kind> = {[K in keyof T as E]: 1};
export type InParens<E extends (Failure)> = E['type'];
export type OnlyUnknown<E extends unknown> = E extends Failure ? E['type'] : never;
export interface Halves<E extends Failure> { first: E }
export interface Halves<E extends Failure> { second: E['type'] }
export type KeyText = {[K in Kind]: ` + "`x-${K}`" + `};
export type ChecksText<E extends Failure> = 'type' extends keyof E ? E['type'] : never;
export type KeyRecord = {[K in Kind]: Record<K, {[P in K]: 1}>};
export type InferTwice<T> = T extends {a: Box<infer U>; b: infer U} ? U : never;
export type PassesRefused<E extends Failure> = {id: string; inner: Strict<E, E>};
type Strict<A extends {type: string}, X extends Failure> = {a: A; kind: X['type']};
export type ToAlias<E extends Failure> = Loose<E>;
type Loose<X extends Anything> = X;
export type WithGlobal<X> = {held: Held<X>; error: Failure};
export interface Parent<C extends Child<Failure>, E extends Failure> { c: C; e: E }
export interface Child<E extends Failure> { parent: Parent<Child<E>, E> }
export type NarrowsUnknown<E extends Failure> = E extends unknown ? (E extends {type: string} ? NeedsType<E> : 0) : 0;
export type Mixed<E extends Failure> = (E & {a: 1})['type'];
`

func lostLimitEntry(t *testing.T, body string) Entry {
	t.Helper()
	return typedEntry(t, map[string]string{
		"types.ts": lostLimitTypes, "globals.d.ts": "type Anything = any;\ndeclare var Held: {new <T>(): Held<T>};\ninterface Held<T> {get(): T}\n",
		"keys.ts": "export type Keyed<K extends string> = {[P in K]: 1};\n",
		"a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type * as T from './types.ts';
export const check = registerPureFn((value: unknown): boolean => {
  const typed = value as ` + body + `;
  return typed !== undefined;
});`}, "check")
}

func TestTypedCode_LostLimits(t *testing.T) {
	refused := []string{"KindOf<T.Failure>", "Aliased<T.Failure, 'x'>", "Imported<T.Failure>", "InUnion<T.Failure>", "InBoth<T.Failure & {a: 1}>",
		"LengthOf<T.UserId>", "AtFixed<T.Failure, 'type'>", "Passes<T.Failure>", "PassesImported<T.Kind>", "ToGlobal<T.Kind>", "Based<T.Kind>",
		"InText<T.Kind>", "AsKeys<T.Kind>", "Spread<T.List>", "SpreadNamed<T.List>", "RestParam<T.List>", "Narrowed<T.Failure>", "Unbox<T.Box<1>>",
		"OfFn", "OverBroken<T.Failure>", "Picked<T.Failure>", "Looked<T.UserId>", "InTuple<T.Failure>", "ByCheckedKey<T.Failure, 'type'>",
		"Chained<T.Failure, T.Failure>", "Renamed<{a: 1}, T.Kind>", "InParens<T.Failure>", "OnlyUnknown<T.Failure>", "Halves<T.Failure>", "KeyText", "PassesNarrowed<T.Failure>",
		// TypeScript would take these copies.
		"Mapped<T.Failure>", "AtKey<T.Failure, 'type'>", "AllValues<T.Failure>", "NarrowedAgain<T.Failure>", "PicksOwn<T.Failure, 'type'>", "PicksNone<T.Failure>", "ChecksKey<T.Failure, 'type'>",
		"TupleAgain<T.Failure>", "ChecksText<T.Failure>", "KeyRecord", "InferTwice<{a: 1; b: 1}>", "PassesRefused<T.Failure>", "Child<T.Failure>", "NarrowsUnknown<T.Failure>"}
	for _, written := range refused {
		t.Run(written, func(t *testing.T) {
			entry := lostLimitEntry(t, "T."+written)
			wantTyped(t, entry, "const typed = value as any;")
			if !strings.HasPrefix(entry.TypedCode, "return (value") {
				t.Errorf("a refused type left a copy:\n%s", entry.TypedCode)
			}
		})
	}
	for written, want := range map[string]string{
		"Boxed<T.Failure>":                      "type Boxed<E extends any> = Array<E>[0];",
		"InferUnread<1>":                        "type InferUnread<T> = T extends any ? 1 : 0;",
		"InferInside<1>":                        "type InferInside<T> = T extends any ? 1 : 0;",
		"InferLimited<{type: 'a'}>":             "type InferLimited<T> = T extends NeedsType<infer U> ? U['type'] : 0;",
		"WithUnknown<{type: 'a'}>":              "type WithUnknown<E extends unknown & {type: string}> = [E['type'], any];",
		"ToAlias<T.Failure>":                    "type ToAlias<E extends any> = Loose<E>;",
		"WithGlobal<1>":                         "type WithGlobal<X> = {held: Held<X>; error: any};",
		"SameLimit<T.Failure>":                  "type SameLimit<_E extends any> = any;",
		"Parent<T.Child<T.Failure>, T.Failure>": "interface Parent<C extends any, E extends any> { c: C; e: E }",
		// Known limit: a mixed type is not judged, so this copy does not compile.
		"Mixed<T.Failure>": "type Mixed<E extends any> = (E & {a: 1})['type'];",
	} {
		t.Run(written, func(t *testing.T) { wantTyped(t, lostLimitEntry(t, "T."+written), want) })
	}
}

// Code with a type error still gets a typed module, and TypeScript reports the error.
func TestTypedCode_LostLimitInBrokenCode(t *testing.T) {
	for written, want := range map[string]string{
		"interface Uses<E extends Failure> extends Missing<E> {a: E}":      "interface Uses<E extends any> extends Missing<E> {a: E}",
		"interface Uses<E extends Failure> extends Missing.Deep<E> {a: E}": "interface Uses<E extends any> extends Missing.Deep<E> {a: E}",
		"interface Uses<E extends Failure> extends (mixin())<E> {a: E}":    "interface Uses<E extends any> extends (mixin())<E> {a: E}",
		"class Uses<E extends Failure> extends (mixin())<E> {a?: E}":       "(value: any): boolean",
		"type Uses<E extends Failure> = {a: Missing<E>}":                   "type Uses<_E extends any> = {a: any}",
		"type Uses<E extends Failure> = {a: import('./gone.ts').Gone<E>}":  "type Uses<_E extends any> = {a: any}",
		"type Uses<E extends Failure> = {a: import('./keys.ts')<E>}":       "type Uses<_E extends any> = {a: any}",
	} {
		t.Run(written, func(t *testing.T) {
			wantTyped(t, typedEntry(t, map[string]string{
				"keys.ts":  "export type Key = 1;\n",
				"types.ts": "export class Failure { type = 'x' }\ndeclare function mixin(): any;\nexport " + written + ";\n",
				"a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type {Failure, Uses} from './types.ts';
export const check = registerPureFn((value: Uses<Failure>): boolean => value !== undefined);`}, "check"), want)
		})
	}
}

// One note reveals the next: Holder refused, Outer loses its limit; `Date` reserved, its copy takes `Date_1`.
func TestTypedCode_RoundsEndWithBothNotes(t *testing.T) {
	const types = `
export class Failure { type = 'x' }
export interface Holder<E extends Failure> { k: E['type'] }
export type Outer<E extends Holder<Failure>> = E['k'];
export interface Chained<Date_1> { free: Date_1; at: Date }
`
	for order, fields := range []string{
		"text: N.Date; all: T.Chained<1>; outer: T.Outer<T.Holder<T.Failure>>",
		"outer: T.Outer<T.Holder<T.Failure>>; all: T.Chained<1>; text: N.Date",
	} {
		prog, typeChecker, _ := overlayProgram(t, map[string]string{"names.ts": "export type Date = string;\n", "types.ts": types, "sample.ts": `
import type * as N from './names.ts';
import type * as T from './types.ts';
export function sample(value: {` + fields + `}) { return value; }
`})
		sourceFile := prog.SourceFile(tspath.CombinePaths(prog.Cwd, "sample.ts"))
		var root *ast.Node
		for _, statement := range sourceFile.Statements.Nodes {
			if statement.Kind == ast.KindFunctionDeclaration {
				root = statement
			}
		}
		copier, text := writeTyped(typeChecker, prog.FS, sourceFile, root, nil)
		// In the second order no copy takes a kept name, so only the types are noted.
		if notes := copier.notes; len(notes.reserved) != 2*(1-order) || len(notes.refused) != 2 {
			t.Errorf("%d names, %d types: want both notes", len(notes.reserved), len(notes.refused))
		}
		if copies := strings.Join(copier.copies, "\n"); !strings.Contains(copies, "type Date_2 = string;") || !strings.Contains(text, "outer: any") {
			t.Errorf("last round:\n%s\n%s", copies, text)
		}
	}
}
