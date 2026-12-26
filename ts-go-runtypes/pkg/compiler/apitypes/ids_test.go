package apitypes

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
)

// A routes type that names itself expands once: the second visit is one member with its type id, not a hang.
func TestExportedMemberIDs_SelfReferencingRoutesFinish(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "tsconfig.json"), `{"compilerOptions": {"strict": true, "noEmit": true, "types": []}, "include": ["api.ts"]}`)
	writeFile(t, filepath.Join(dir, "api.ts"), "type PublicApi<T> = {[K in keyof T]: T[K] extends {r: any} ? PublicApi<T[K]> : string};\n"+
		"interface R { r: 1; sub: R }\nexport declare const api: PublicApi<R>;\n")
	prog, err := program.New(program.Options{Cwd: dir, TsconfigPath: filepath.Join(dir, "tsconfig.json")})
	if err != nil {
		t.Fatal(err)
	}
	typeChecker, release := prog.TS.GetTypeChecker(context.Background())
	defer release()
	module := typeChecker.GetSymbolAtLocation(prog.SourceFile(filepath.Join(dir, "api.ts")).AsNode())
	computer := typeid.New(typeChecker).SetEnvironment(prog.EnvironmentFile)
	done := make(chan map[string]string, 1)
	go func() { done <- exportedMemberIDs(typeChecker, module, computer, []string{"api"}) }()
	select {
	case ids := <-done:
		if len(ids) != 2 || ids["api.r"] == "" || ids["api.sub"] == "" {
			t.Errorf("want api.r and api.sub, got %v", ids)
		}
		if again := exportedMemberIDs(typeChecker, module, computer, []string{"api"}); again["api.sub"] != ids["api.sub"] {
			t.Errorf("the self-reference's id is not stable: %s then %s", ids["api.sub"], again["api.sub"])
		}
	case <-time.After(2 * time.Second):
		// panic, not t.Fatal: the expanding goroutine would keep running on the released checker until OOM.
		panic("cycle not guarded: expanding a self-referencing PublicApi type did not finish in 2s")
	}
}
