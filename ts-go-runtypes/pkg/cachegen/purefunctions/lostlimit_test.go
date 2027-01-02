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
export type Mixed<E extends Failure> = (E & {a: 1})['type'];
`

func lostLimitEntry(t *testing.T, body string) Entry {
	t.Helper()
	return typedEntry(t, map[string]string{
		"types.ts": lostLimitTypes, "keys.ts": "export type Keyed<K extends string> = {[P in K]: 1};\n",
		"a.ts": `
import {registerPureFn} from '@mionjs/run-types/runtime';
import type * as T from './types.ts';
export const check = registerPureFn((value: unknown): boolean => {
  const typed = value as ` + body + `;
  return typed !== undefined;
});`}, "check")
}

// A copy that needs the limit it lost is `any` and copies nothing; any other keeps its text.
func TestTypedCode_LostLimits(t *testing.T) {
	refused := []string{"KindOf<T.Failure>", "Aliased<T.Failure, 'x'>", "Imported<T.Failure>", "InUnion<T.Failure>", "InBoth<T.Failure & {a: 1}>",
		"LengthOf<T.UserId>", "AtFixed<T.Failure, 'type'>", "Passes<T.Failure>", "PassesImported<T.Kind>", "ToGlobal<T.Kind>", "Based<T.Kind>",
		"InText<T.Kind>", "AsKeys<T.Kind>", "Spread<T.List>", "SpreadNamed<T.List>", "RestParam<T.List>", "Narrowed<T.Failure>", "Unbox<T.Box<1>>",
		"OfFn", "OverBroken<T.Failure>"}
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
		"Mapped<T.Failure>":         "type Mapped<E extends any> = {[K in keyof E]: E[K]};",
		"AtKey<T.Failure, 'type'>":  "type AtKey<E extends any, K extends keyof E> = E[K];",
		"AllValues<T.Failure>":      "type AllValues<E extends any> = E[keyof E];",
		"NarrowedAgain<T.Failure>":  "type NarrowedAgain<E extends any> = E extends {type: string} ? E['type'] : never;",
		"PassesNarrowed<T.Failure>": "type PassesNarrowed<E> = E extends any ? (E extends {type: string} ? NeedsType<E> : 0) : 0;",
		"SameLimit<T.Failure>":      "type SameLimit<E extends any> = Both<E, E>;",
		"Boxed<T.Failure>":          "type Boxed<E extends any> = Array<E>[0];",
		"InferUnread<1>":            "type InferUnread<T> = T extends any ? 1 : 0;",
		"InferInside<1>":            "type InferInside<T> = T extends any ? 1 : 0;",
		"InferLimited<{type: 'a'}>": "type InferLimited<T> = T extends NeedsType<infer U> ? U['type'] : 0;",
		// Known limit: a mixed type is not judged, so this copy does not compile.
		"Mixed<T.Failure>": "type Mixed<E extends any> = (E & {a: 1})['type'];",
	} {
		t.Run(written, func(t *testing.T) { wantTyped(t, lostLimitEntry(t, "T."+written), want) })
	}
}

// Each round notes one thing the one before hid: Holder breaks, so Outer loses its limit; `Date_1` is free until
// `Date` is reserved. The result is that of a source with the fields in any order.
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
		notes, rounds, learned := newCopyNotes(), 0, 0
		var copier *typeCopier
		var text string
		for grew := true; grew; grew = notes.grew {
			notes.grew = false
			copier = newTypeCopier(typeChecker, prog.FS, root, notes)
			text = copier.render(sourceFile, root, nil)
			rounds++
			size := len(notes.reserved) + len(notes.refused)
			if notes.grew != (size > learned) {
				t.Fatalf("round %d: grew = %v, the notes went from %d to %d", rounds, notes.grew, learned, size)
			}
			learned = size
		}
		// In the second order no copy takes a kept name, so only the types are noted.
		if rounds != 3 || len(notes.reserved) != 2*(1-order) || len(notes.refused) != 2 {
			t.Errorf("%d rounds, %d names, %d types: want three rounds and both notes", rounds, len(notes.reserved), len(notes.refused))
		}
		if copies := strings.Join(copier.copies, "\n"); !strings.Contains(copies, "type Date_2 = string;") || !strings.Contains(text, "outer: any") {
			t.Errorf("last round:\n%s\n%s", copies, text)
		}
	}
}
