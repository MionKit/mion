package typeid_test

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
)

// A dev server keeps one computer per edit, so a list that outlives its call would grow for the whole session.
func TestComputeVisited_HandsOverEachTypeOnceAndKeepsNone(t *testing.T) {
	typeChecker, types := exportedTypes(t, `
export type Leaf = {k: string};
export type Holder = {leaf: Leaf};
export type Loop = {next?: Loop; leaf: Leaf};
export type Mine<T> = {[K in keyof T]: T[K]};
export type Mapped = Mine<Id>;
export type Id = string & {readonly __brand: 'Id'};
export interface Deep<T> {next: Deep<T[]>}
export type TooDeep = Deep<string>;
`)
	computer := typeid.New(typeChecker)
	visit := func(name string) map[*checker.Type]int {
		t.Helper()
		id, visited := computer.ComputeVisited(types[name])
		if computer.CollectsVisitedForTest() {
			t.Errorf("%s: the list must not outlive the call", name)
		}
		if !computer.DepthExceeded() && id != typeid.New(typeChecker).Compute(types[name]) {
			t.Errorf("%s: the id must be the one of Compute", name)
		}
		times := map[*checker.Type]int{}
		for _, tsType := range visited {
			times[tsType]++
		}
		return times
	}

	if first := visit("Holder"); first[types["Holder"]] != 1 || first[types["Leaf"]] != 1 {
		t.Errorf("want Holder and Leaf once each, got %v", first)
	}
	if again := visit("Holder"); len(again) != 0 {
		t.Errorf("a known type is not walked again, got %v", again)
	}
	if loop := visit("Loop"); loop[types["Loop"]] != 1 || loop[types["Leaf"]] != 0 {
		t.Errorf("want Loop once and the known Leaf not at all, got %v", loop)
	}
	if mapped := visit("Mapped"); mapped[types["Mapped"]] != 1 || mapped[types["Id"]] != 1 {
		t.Errorf("want Mapped as written and the Id it is read as, got %v", mapped)
	}
	visit("TooDeep")
	if !computer.DepthExceeded() {
		t.Fatal("Deep must be too deep")
	}
}
