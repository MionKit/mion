package tsimports_test

import (
	"context"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/tsimports"
)

// dropUnused applies DropLeftUnused to source, whose spans are written «like this».
func dropUnused(t *testing.T, fileName, source string) string {
	t.Helper()
	var spans [][2]int
	for {
		start := strings.Index(source, "«")
		if start < 0 {
			break
		}
		source = strings.Replace(source, "«", "", 1)
		end := strings.Index(source, "»")
		source = strings.Replace(source, "»", "", 1)
		spans = append(spans, [2]int{start, end})
	}
	cwd := tspath.NormalizePath(t.TempDir())
	files := map[string]string{
		fileName: source,
		"deps.ts": "export interface A {a: string}\nexport interface B {b: string}\nexport interface C {c: string}\n" +
			"export const val = 1;\nexport default class Main {}\nexport namespace React { export const createElement = 1; }\n",
	}
	overlay, names := map[string]string{}, []string{}
	for name, text := range files {
		names = append(names, tspath.ResolvePath(cwd, name))
		overlay[tspath.ResolvePath(cwd, name)] = text
	}
	prog, err := program.NewInferred(program.Options{Cwd: cwd, SingleThreaded: true, Overlay: overlay}, names)
	if err != nil {
		t.Fatal(err)
	}
	typeChecker, release := prog.TS.GetTypeChecker(context.Background())
	defer release()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, fileName))
	out := source
	edits := tsimports.DropLeftUnused(sourceFile, fileName, typeChecker, spans)
	for index := len(edits) - 1; index >= 0; index-- {
		if strings.ContainsAny(source[edits[index].Start:edits[index].End], "\r\n") {
			t.Errorf("edit %+v spans a line break", edits[index])
		}
		out = out[:edits[index].Start] + edits[index].Text + out[edits[index].End:]
	}
	return out
}

func TestDropLeftUnused(t *testing.T) {
	for _, row := range []struct{ name, source, want string }{
		{"a type import", "import type {A} from './deps.ts';\nuse(«(x: A) => x»);", "\nuse((x: A) => x);"},
		{"a value import", "import {A} from './deps.ts';\nuse(«(x: A) => x»);", "import {} from './deps.ts';\nuse((x: A) => x);"},
		{"a type specifier", "import {type A} from './deps.ts';\nuse(«(x: A) => x»);", "import {} from './deps.ts';\nuse((x: A) => x);"},
		{"an alias", "import type {A as Other} from './deps.ts';\nuse(«(x: Other) => x»);", "\nuse((x: Other) => x);"},
		{"a type namespace", "import type * as All from './deps.ts';\nuse(«(x: All.A) => x»);", "\nuse((x: All.A) => x);"},
		{"a value namespace", "import * as All from './deps.ts';\nuse(«(x: All.A) => x»);", "import {} from './deps.ts';\nuse((x: All.A) => x);"},
		{"a default", "import Main from './deps.ts';\nuse(«(x: Main) => x»);", "import {} from './deps.ts';\nuse((x: Main) => x);"},
		{"a type default", "import type Main from './deps.ts';\nuse(«(x: Main) => x»);", "\nuse((x: Main) => x);"},
		{"a name beside the author's unused one", "import type {A, B} from './deps.ts';\nuse(«(x: A) => x»);", "import type {B} from './deps.ts';\nuse((x: A) => x);"},
		{"a span that starts at the name", "import {val} from './deps.ts';\nuse(1, «val»);", "import {} from './deps.ts';\nuse(1, val);"},
		{"a default beside a kept name", "import Main, {val} from './deps.ts';\nuse(val, «(x: Main) => x»);", "import {val} from './deps.ts';\nuse(val, (x: Main) => x);"},
		{"a default beside a kept namespace", "import Main, * as All from './deps.ts';\nuse(All, «(x: Main) => x»);", "import * as All from './deps.ts';\nuse(All, (x: Main) => x);"},
		{"a name beside a kept default", "import Main, {A} from './deps.ts';\nuse(Main, «(x: A) => x»);", "import Main from './deps.ts';\nuse(Main, (x: A) => x);"},
		{"a default and a name", "import Main, {A} from './deps.ts';\nuse(«(x: A, y: Main) => x»);", "import {} from './deps.ts';\nuse((x: A, y: Main) => x);"},
		{"the first name", "import {A, val} from './deps.ts';\nuse(val, «(x: A) => x»);", "import {val} from './deps.ts';\nuse(val, (x: A) => x);"},
		{"the last name", "import {val, A} from './deps.ts';\nuse(val, «(x: A) => x»);", "import {val} from './deps.ts';\nuse(val, (x: A) => x);"},
		{"the names around one", "import {A, val, B, C,} from './deps.ts';\nuse(val, «(x: A, y: B, z: C) => x»);", "import {val,} from './deps.ts';\nuse(val, (x: A, y: B, z: C) => x);"},
		{"names between two", "import type {A, B, C} from './deps.ts';\nlet a: A, c: C;\nuse(«(y: B) => y»);", "import type {A, C} from './deps.ts';\nlet a: A, c: C;\nuse((y: B) => y);"},
		{"names on their own lines", "import {\r\n  A, // a note\r\n  val,\r\n  B,\r\n} from './deps.ts';\nuse(val, «(x: A, y: B) => x»);",
			"import {\r\n  \r\nval\r\n,\r\n} from './deps.ts';\nuse(val, (x: A, y: B) => x);"},
		{"a statement on many lines", "import type {\n  A,\n} from './deps.ts';\nuse(«(x: A) => x»);", "\n\n\nuse((x: A) => x);"},
		{"a use in two spans", "import type {A} from './deps.ts';\nuse(«(x: A) => x», «(x: A) => 1»);", "\nuse((x: A) => x, (x: A) => 1);"},
		{"another name spelled alike", "import type {A} from './deps.ts';\nuse(«(x: A) => x», (A: number) => A, {A: 1});", "\nuse((x: A) => x, (A: number) => A, {A: 1});"},
		{"a re-export from a module", "import type {A} from './deps.ts';\nexport type {A} from './deps.ts';\nuse(«(x: A) => x»);", "\nexport type {A} from './deps.ts';\nuse((x: A) => x);"},
		{"another name exported as it", "import type {A} from './deps.ts';\ninterface Own {}\nexport type {Own as A};\nuse(«(x: A) => x»);", "\ninterface Own {}\nexport type {Own as A};\nuse((x: A) => x);"},
	} {
		if got := dropUnused(t, "main.ts", row.source); got != row.want {
			t.Errorf("%s:\ngot  %q\nwant %q", row.name, got, row.want)
		}
	}
}

func TestDropLeftUnused_KeepsWhatTheFileStillNames(t *testing.T) {
	const typeUse = "\nuse(«(x: A) => x»);"
	for _, row := range []struct{ name, fileName, source string }{
		{"no span", "main.ts", "import type {A} from './deps.ts';"},
		{"the author's own unused name", "main.ts", "import type {B} from './deps.ts';\nuse(«1»);"},
		{"a type used outside", "main.ts", "import type {A} from './deps.ts';\nlet a: A;" + typeUse},
		{"a value used outside, a type inside", "main.ts", "import Main from './deps.ts';\nnew Main();\nuse(«(x: Main) => x»);"},
		{"a shorthand property", "main.ts", "import {val} from './deps.ts';\nuse({val}, «() => val»);"},
		{"export {A}", "main.ts", "import {A} from './deps.ts';\nexport {A};" + typeUse},
		{"export type {A}", "main.ts", "import type {A} from './deps.ts';\nexport type {A};" + typeUse},
		{"export {A as B}", "main.ts", "import type {A} from './deps.ts';\nexport type {A as B};" + typeUse},
		{"export default", "main.ts", "import Main from './deps.ts';\nexport default Main;\nuse(«(x: Main) => x»);"},
		{"a typeof query", "main.ts", "import {val} from './deps.ts';\ntype Val = typeof val;\nuse(«() => val»);"},
		{"a name of a module not found", "main.ts", "import type {A} from './gone.ts';\nlet a: A;" + typeUse},
		{"a name of a module not found, in a span only", "main.ts", "// @ts-expect-error\nimport type {A} from './gone.ts';" + typeUse},
		{"import A = require", "main.ts", "import A = require('./deps.ts');" + typeUse},
		{"an element's factory", "main.tsx", "import {React} from './deps.ts';\nexport const element = <div />;\nuse(«() => React.createElement»);"},
		{"a fragment's factory", "main.tsx", "import {React} from './deps.ts';\nexport const element = <></>;\nuse(«() => React.createElement»);"},
		{"a JavaScript file", "main.js", "import {A} from './deps.ts';\nuse(«() => A»);"},
	} {
		want := strings.NewReplacer("«", "", "»", "").Replace(row.source)
		if got := dropUnused(t, row.fileName, row.source); got != want {
			t.Errorf("%s:\ngot  %q\nwant %q", row.name, got, want)
		}
	}
}
