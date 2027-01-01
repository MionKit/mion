package typeid_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// budgetSource is an ordinary, perfectly legitimate type: a handful of nested
// objects, nowhere near maxWalkDepth. It resolves cleanly under the real
// budget and is refused only when the budget is moved below its node count.
const budgetSource = `import {getRunTypeId} from '@mionjs/run-types';
interface Leaf {a: string; b: number; c: boolean}
interface Branch {one: Leaf; two: Leaf; three: Leaf}
export const id = getRunTypeId<{left: Branch; right: Branch; extra: Leaf}>();
`

func diagnosticCodes(response protocol.Response) []string {
	codes := make([]string, 0, len(response.Diagnostics))
	for _, diagnostic := range response.Diagnostics {
		codes = append(codes, diagnostic.Code)
	}
	return codes
}

// TestWalkBudget_OpsCapRefusesTheSite pins maxWalkOps, which maxWalkDepth hides: a spiral goes deep before wide,
// so no fixture reaches the op count. The ops cap bounded a fuzz hang where tsgo minted a type per shallow member query.
// One test on purpose: the same source resolving under the real budget proves the refusal came from the cap.
func TestWalkBudget_OpsCapRefusesTheSite(t *testing.T) {
	_, resolved := scanUnderLib(t, "es2023", budgetSource)
	if len(resolved.Sites) != 1 {
		t.Fatalf("under the real budget the type must resolve, got %d sites", len(resolved.Sites))
	}

	defer typeid.SetMaxWalkOpsForTest(3)()

	_, capped := scanUnderLib(t, "es2023", budgetSource)
	if len(capped.Sites) != 0 {
		t.Fatalf("with the ops budget at 3 the walk must latch and emit no site, got %d", len(capped.Sites))
	}
	// marker-type-too-deep is the classification for a latch with no
	// dominant named type on the stack; marker-self-instantiating-generic names one when there is.
	codes := diagnosticCodes(capped)
	if !slices.Contains(codes, "marker-type-too-deep") && !slices.Contains(codes, "marker-self-instantiating-generic") {
		t.Fatalf("a latched walk must be diagnosed, got %v", codes)
	}
}

// TestWalkBudget_OpsCapIsRestored — the seam is a test knob, so a leaked cap
// would silently refuse every later site in the package. Pin the restore.
func TestWalkBudget_OpsCapIsRestored(t *testing.T) {
	typeid.SetMaxWalkOpsForTest(3)()
	_, response := scanUnderLib(t, "es2023", budgetSource)
	if len(response.Sites) != 1 {
		t.Fatalf("after restore the type must resolve again, got %d sites", len(response.Sites))
	}
}

// linkedSource declares linked interfaces M1..M<count> and asks for the ids of typeName in both forms.
func linkedSource(count int, typeName string) string {
	return "import {getRunTypeId} from '@mionjs/run-types';\n" +
		strings.Join(testfixtures.LinkedInterfaces("M", count, "r%[1]d?: M%[1]d", func(self int) string { return fmt.Sprintf("n%d: string", self) }), "") +
		callsInBothForms(typeName)
}

func callsInBothForms(typeName string) string {
	return fmt.Sprintf("declare const value: %[1]s;\nexport const a = getRunTypeId<%[1]s>();\nexport const b = getRunTypeId(value);\n", typeName)
}

// Each interface of a linked group is walked once, never once per path to it: 14 of them have billions of paths.
func TestWalkBudget_LinkedInterfacesAreWalkedOnce(t *testing.T) {
	defer typeid.SetMaxWalkOpsForTest(2000)()
	_, response := scanUnderLib(t, "es2023", linkedSource(14, "M1"))
	if len(response.Sites) != 2 || response.Sites[0].ID != response.Sites[1].ID {
		t.Fatalf("both forms must resolve to one id within 2000 steps, got %v, %v", response.Sites, response.Diagnostics)
	}
}

// A chain linked both ways is as deep as it is long from its end, and half of that from its middle: it resolves or is
// refused as a whole, never by the member that is read first.
func TestWalkBudget_LinkedChainIsRefusedFromAnyMember(t *testing.T) {
	for _, tc := range []struct {
		length int
		sites  int
	}{{60, 2}, {70, 0}} {
		for _, first := range []int{1, tc.length / 2} {
			t.Run(fmt.Sprintf("%d from %d", tc.length, first), func(t *testing.T) {
				var source strings.Builder
				source.WriteString("import {getRunTypeId} from '@mionjs/run-types';\n")
				for index := 1; index <= tc.length; index++ {
					fmt.Fprintf(&source, "interface M%d {n%d: string;", index, index)
					if index > 1 {
						fmt.Fprintf(&source, " previous?: M%d;", index-1)
					}
					if index < tc.length {
						fmt.Fprintf(&source, " next?: M%d;", index+1)
					}
					source.WriteString("}\n")
				}
				_, response := scanUnderLib(t, "es2023", source.String()+callsInBothForms(fmt.Sprintf("M%d", first)))
				if len(response.Sites) != tc.sites {
					t.Errorf("want %d sites, got %v, %v", tc.sites, response.Sites, response.Diagnostics)
				}
				if codes := diagnosticCodes(response); len(codes) != 2-tc.sites || len(codes) > 0 && codes[0] != "marker-type-too-deep" {
					t.Errorf("each refused call must be diagnosed, got %v", response.Diagnostics)
				}
			})
		}
	}
}

// exportedTypes returns each type exported by source and the checker that owns them.
func exportedTypes(t *testing.T, source string) (*checker.Checker, map[string]*checker.Type) {
	t.Helper()
	cwd := tspath.NormalizePath(t.TempDir())
	path := tspath.ResolvePath(cwd, "test.ts")
	prog, err := program.NewInferred(program.Options{Cwd: cwd, SingleThreaded: true, Overlay: map[string]string{path: source}}, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	typeChecker, release := prog.TS.GetTypeChecker(context.Background())
	t.Cleanup(release)
	types := map[string]*checker.Type{}
	for name, symbol := range typeChecker.GetSymbolAtLocation(prog.SourceFile(path).AsNode()).Exports {
		types[name] = checker.Checker_getDeclaredTypeOfSymbol(typeChecker, symbol)
	}
	return typeChecker, types
}

// idTexts returns the id text of each type alias exported by source, before it is hashed.
func idTexts(t *testing.T, source string) map[string]string {
	t.Helper()
	typeChecker, types := exportedTypes(t, source)
	computer := typeid.New(typeChecker)
	texts := map[string]string{}
	for name, tsType := range types {
		texts[name] = computer.Compute(tsType)
	}
	return texts
}

// An id is text up to 64 KB, else a digest: a parent embeds it, so it never holds more than that per child.
func TestWalkBudget_LongIDsAreDigests(t *testing.T) {
	half := "'" + strings.Repeat("x", 40_000) + "'"
	texts := idTexts(t, `export type Short = {one: 'x'; two: 'y'};
export type Long = {one: `+half+`; two: `+half+`};
export type HoldsLong = {one: Long; two: Long};
export type ShortGroup = {field: 'x'; other: {field: 'x'; back?: ShortGroup}};
export type LongGroup = {field: `+half+`; other: {field: `+half+`; back?: LongGroup}};
`)
	digest := regexp.MustCompile("^#[0-9a-f]{64}$")
	for name, want := range map[string]bool{"Short": false, "Long": true, "HoldsLong": false, "ShortGroup": false, "LongGroup": true} {
		if text := texts[name]; text == "" || len(text) > 300 || digest.MatchString(text) != want {
			t.Errorf("%s: want a digest: %v, got %d characters: %.80s", name, want, len(text), text)
		}
	}
	if strings.Count(texts["HoldsLong"], texts["Long"]) != 2 {
		t.Errorf("a parent holds the digest of each child: %s", texts["HoldsLong"])
	}
}

// An optional member's union, less its `undefined`, gets the id of the same union written out, past the length limit too.
func TestWalkBudget_LongUnionOfAnOptionalMember(t *testing.T) {
	arm := func(letter string) string { return "{" + letter + ": '" + strings.Repeat(letter, 40_000) + "'}" }
	response, root := rootFor(t, "import {getRunTypeId} from '@mionjs/run-types';\ntype Either = "+arm("a")+" | "+arm("b")+` | null;
declare const value: {one: Either; two?: Either};
getRunTypeId<{one: Either; two?: Either}>();
getRunTypeId(value);
`)
	children := map[string]string{}
	for _, node := range response.Dispatch(protocol.Request{Op: protocol.OpDump}).RunTypes {
		for _, member := range root.Children {
			if node.ID == member.ID {
				children[node.Name] = node.Child.ID
			}
		}
	}
	if len(children) != 2 || children["one"] != children["two"] {
		t.Errorf("both members must share one union: %v", children)
	}
}
