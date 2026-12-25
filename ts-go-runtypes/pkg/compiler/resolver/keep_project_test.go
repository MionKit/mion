package resolver_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const (
	keepProjectStatic = `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{name: string}>();
`
	keepProjectReflect = `import {getRunTypeId} from '@mionjs/run-types';
const sample = {name: 'Ada'};
export const id = getRunTypeId(sample);
`
)

// keepProjectSession is a server over a disk project whose tsconfig includes src only.
func keepProjectSession(t *testing.T) (*resolver.Session, string) {
	t.Helper()
	dir := tspath.NormalizePath(t.TempDir())
	writeDisk(t, tspath.ResolvePath(dir, "tsconfig.json"), `{"compilerOptions": {"strict": true, "noEmit": true, "types": []}, "include": ["src"]}`)
	writeDisk(t, tspath.ResolvePath(dir, "src/static.ts"), keepProjectStatic)
	writeDisk(t, tspath.ResolvePath(dir, "src/reflect.ts"), keepProjectReflect)
	writeDisk(t, tspath.ResolvePath(dir, "src/removed.ts"), "export const removed = 1;\n")
	writeDisk(t, tspath.ResolvePath(dir, "test/outside.ts"), keepProjectStatic)
	session := resolver.NewServer(resolver.Options{Cwd: dir, TsconfigPath: "tsconfig.json", SingleThreaded: true})
	t.Cleanup(session.Close)
	return session, dir
}

func keepProjectUpload(t *testing.T, session *resolver.Session, keepProject bool, sources map[string]string) {
	t.Helper()
	request := protocol.Request{Op: protocol.OpSetSources, Sources: withRealMarker(t, sources), KeepProject: keepProject}
	if resp := session.Dispatch(request); resp.Error != "" {
		t.Fatalf("setSources: %s", resp.Error)
	}
}

func keepProjectScanID(t *testing.T, session *resolver.Session, file string) string {
	t.Helper()
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{file}})
	if resp.Error != "" {
		t.Fatalf("scanFiles %s: %s", file, resp.Error)
	}
	if len(resp.Sites) != 1 {
		t.Fatalf("scanFiles %s: got %d sites, want 1", file, len(resp.Sites))
	}
	return resp.Sites[0].ID
}

func assertNotInProgram(t *testing.T, session *resolver.Session, file string) {
	t.Helper()
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{file}})
	if !strings.Contains(resp.Error, "source file not in program") {
		t.Fatalf("%s must be outside the program; got error %q", file, resp.Error)
	}
}

func TestSetSources_KeepProject(t *testing.T) {
	t.Run("static form uploaded, reflection form read from disk", func(t *testing.T) {
		session, _ := keepProjectSession(t)
		keepProjectUpload(t, session, true, map[string]string{"src/static.ts": "// drifted\n" + keepProjectStatic})
		if staticID, reflectID := keepProjectScanID(t, session, "src/static.ts"), keepProjectScanID(t, session, "src/reflect.ts"); staticID != reflectID {
			t.Fatalf("both forms must share one id: static %s, reflection %s", staticID, reflectID)
		}
		assertNotInProgram(t, session, "test/outside.ts")
	})

	t.Run("reflection form uploaded, static form read from disk", func(t *testing.T) {
		session, _ := keepProjectSession(t)
		keepProjectUpload(t, session, true, map[string]string{"src/reflect.ts": "// drifted\n" + keepProjectReflect})
		if staticID, reflectID := keepProjectScanID(t, session, "src/static.ts"), keepProjectScanID(t, session, "src/reflect.ts"); staticID != reflectID {
			t.Fatalf("both forms must share one id: static %s, reflection %s", staticID, reflectID)
		}
		assertNotInProgram(t, session, "test/outside.ts")
	})

	t.Run("an uploaded text wins over the disk", func(t *testing.T) {
		session, _ := keepProjectSession(t)
		keepProjectUpload(t, session, true, map[string]string{"src/static.ts": `import {getRunTypeId} from '@mionjs/run-types';
export const id = getRunTypeId<{renamed: string}>();
`})
		if keepProjectScanID(t, session, "src/static.ts") == keepProjectScanID(t, session, "src/reflect.ts") {
			t.Fatal("the uploaded type differs from the one on disk, so the ids must differ")
		}
	})

	t.Run("a file created or deleted since the last upload is followed", func(t *testing.T) {
		session, dir := keepProjectSession(t)
		keepProjectUpload(t, session, true, nil)
		if err := os.Remove(tspath.ResolvePath(dir, "src/removed.ts")); err != nil {
			t.Fatal(err)
		}
		writeDisk(t, tspath.ResolvePath(dir, "src/created-static.ts"), keepProjectStatic)
		writeDisk(t, tspath.ResolvePath(dir, "src/created-reflect.ts"), keepProjectReflect)
		keepProjectUpload(t, session, true, map[string]string{"src/static.ts": keepProjectStatic})
		assertNotInProgram(t, session, "src/removed.ts")
		if staticID, reflectID := keepProjectScanID(t, session, "src/created-static.ts"), keepProjectScanID(t, session, "src/created-reflect.ts"); staticID != reflectID {
			t.Fatalf("both forms must share one id: static %s, reflection %s", staticID, reflectID)
		}
	})

	t.Run("an upload never reorders the program", func(t *testing.T) {
		session, _ := keepProjectSession(t)
		keepProjectUpload(t, session, true, nil)
		before := session.ProgramSourceFiles()
		keepProjectUpload(t, session, true, map[string]string{"src/static.ts": "// drifted\n" + keepProjectStatic})
		if after := session.ProgramSourceFiles(); !slices.Equal(before, after) {
			t.Fatalf("program order changed:\nbefore %v\nafter  %v", before, after)
		}
	})

	t.Run("unset, the uploaded files are the whole program", func(t *testing.T) {
		session, _ := keepProjectSession(t)
		keepProjectUpload(t, session, false, map[string]string{"src/static.ts": keepProjectStatic})
		keepProjectScanID(t, session, "src/static.ts")
		assertNotInProgram(t, session, "src/reflect.ts")
		keepProjectUpload(t, session, false, map[string]string{"src/reflect.ts": keepProjectReflect})
		keepProjectScanID(t, session, "src/reflect.ts")
		assertNotInProgram(t, session, "src/static.ts")
	})
}
