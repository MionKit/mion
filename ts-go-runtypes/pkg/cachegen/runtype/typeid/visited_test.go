package typeid_test

import (
	"context"
	"testing"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
)

// A dev server keeps one computer per edit, so a list that outlives its call would grow for the whole session.
func TestComputeVisited_HandsOverEachTypeOnceAndKeepsNone(t *testing.T) {
	cwd := tspath.NormalizePath(t.TempDir())
	path := tspath.ResolvePath(cwd, "test.ts")
	prog, err := program.NewInferred(program.Options{Cwd: cwd, SingleThreaded: true, Overlay: map[string]string{path: `
export type Leaf = {k: string};
export type Holder = {leaf: Leaf};
export type Loop = {next?: Loop; leaf: Leaf};
export type Mine<T> = {[K in keyof T]: T[K]};
export type Mapped = Mine<Id>;
export type Id = string & {readonly __brand: 'Id'};
export interface Deep<T> {next: Deep<T[]>}
export type TooDeep = Deep<string>;
`}}, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	typeChecker, release := prog.TS.GetTypeChecker(context.Background())
	defer release()
	exports := typeChecker.GetSymbolAtLocation(prog.SourceFile(path).AsNode()).Exports
	declared := func(name string) *checker.Type {
		return checker.Checker_getDeclaredTypeOfSymbol(typeChecker, exports[name])
	}
	computer := typeid.New(typeChecker)
	visit := func(name string) map[*checker.Type]int {
		t.Helper()
		id, visited := computer.ComputeVisited(declared(name))
		if computer.CollectsVisitedForTest() {
			t.Errorf("%s: the list must not outlive the call", name)
		}
		if !computer.DepthExceeded() && id != typeid.New(typeChecker).Compute(declared(name)) {
			t.Errorf("%s: the id must be the one of Compute", name)
		}
		times := map[*checker.Type]int{}
		for _, tsType := range visited {
			times[tsType]++
		}
		return times
	}

	if first := visit("Holder"); first[declared("Holder")] != 1 || first[declared("Leaf")] != 1 {
		t.Errorf("want Holder and Leaf once each, got %v", first)
	}
	if again := visit("Holder"); len(again) != 0 {
		t.Errorf("a known type is not walked again, got %v", again)
	}
	if loop := visit("Loop"); loop[declared("Loop")] != 1 || loop[declared("Leaf")] != 0 {
		t.Errorf("want Loop once and the known Leaf not at all, got %v", loop)
	}
	if mapped := visit("Mapped"); mapped[declared("Mapped")] != 1 || mapped[declared("Id")] != 1 {
		t.Errorf("want Mapped as written and the Id it is read as, got %v", mapped)
	}
	visit("TooDeep")
	if !computer.DepthExceeded() {
		t.Fatal("Deep must be too deep")
	}
	computer.EqualTypes(declared("Leaf"), declared("Loop"))
	if computer.CollectsVisitedForTest() {
		t.Error("a comparison collects nothing")
	}
}
