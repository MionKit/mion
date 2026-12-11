package resolver

import (
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
)

// After a Program swap the pure-fn index extracts through the session's fresh memo, never the dropped one.
func TestSetProgram_BindsTheIndexToTheFreshMemo(t *testing.T) {
	cwd := tspath.NormalizePath(t.TempDir())
	file := tspath.ResolvePath(cwd, "a.ts")
	open := func() *program.Program {
		prog, err := program.NewInferred(program.Options{Cwd: cwd, SingleThreaded: true, Overlay: map[string]string{file: "export const a = 1;\n"}}, []string{file})
		if err != nil {
			t.Fatal(err)
		}
		return prog
	}
	sess, err := New(open(), Options{Cwd: cwd, SingleThreaded: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	if err := sess.SetProgram(open()); err != nil {
		t.Fatal(err)
	}
	if sess.pureFnIndex.Bound().Cache != sess.pureFnFileCache {
		t.Error("the pure-fn index is bound to the previous Program's memo")
	}
}
