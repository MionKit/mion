package metastrip_test

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/compiler"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// typePair is one random type written with brands and metadata, and the plain type it means.
type typePair struct{ branded, plain string }

var leafPairs = []typePair{
	{"TF.Email", "string"},
	{"TF.String<{maxLength: 9}, 'UserId'>", "string"},
	{"TF.Number<{min: 1}>", "number"},
	{"TF.BigInt<{min: 1n}>", "bigint"},
	{"TF.UUID", "string"},
	{"TF.Lowercase", "string"},
	{"number & {unit?: ['kg']}", "number"},
	{"{unit?: ['kg']} & number", "number"},
	{"'a' & {x?: 1}", "'a'"},
	{"TF.Date<{min: '2020-01-01T00:00:00Z'}>", "Date"},
	{"TF.Url", "URL"},
	{"TFT.PlainDate", "Temporal.PlainDate"},
	{"string", "string"},
	{"number", "number"},
	{"boolean", "boolean"},
	{"null", "null"},
	{"Date", "Date"},
}

// fuzzFile draws declarations D0..Dn, some through project aliases, and their plain twins P0..Pn.
type fuzzFile struct {
	rng     *rand.Rand
	aliases []string
	decls   []typePair
}

func (file *fuzzFile) draw(depth int) typePair {
	if depth == 0 {
		return leafPairs[file.rng.Intn(len(leafPairs))]
	}
	child := func() typePair { return file.draw(depth - 1) }
	switch file.rng.Intn(13) {
	case 0:
		inner := child()
		return typePair{"(" + inner.branded + ")[]", "(" + inner.plain + ")[]"}
	case 1:
		inner := child()
		return typePair{"TF.FormattedArray<(" + inner.branded + ")[], {maxItems: 3}>", "(" + inner.plain + ")[]"}
	case 2:
		inner := child()
		return typePair{"TF.FormattedSet<Set<" + inner.branded + ">, {minItems: 1}>", "Set<" + inner.plain + ">"}
	case 3:
		inner := child()
		return typePair{"TF.FormattedMap<Map<string, " + inner.branded + ">, {maxItems: 2}>", "Map<string, " + inner.plain + ">"}
	case 4:
		first, second := child(), child()
		return typePair{"{a: " + first.branded + "; c?: " + second.branded + "}", "{a: " + first.plain + "; c?: " + second.plain + "}"}
	case 5:
		first, second := child(), child()
		return typePair{"{\n  a: " + first.branded + ";\n  c: " + second.branded + ";\n}", "{a: " + first.plain + "; c: " + second.plain + "}"}
	case 6:
		inner := child()
		return typePair{"TF.FormattedObject<{a: " + inner.branded + "}, {minProperties: 1}>", "{a: " + inner.plain + "}"}
	case 7:
		first, second := child(), child()
		return typePair{"(" + first.branded + " | " + second.branded + " | undefined)", "(" + first.plain + " | " + second.plain + " | undefined)"}
	case 8:
		first, second := child(), child()
		return typePair{"[" + first.branded + ", " + second.branded + "]", "[" + first.plain + ", " + second.plain + "]"}
	case 9:
		first, second := child(), child()
		return typePair{"((x: " + first.branded + ") => " + second.branded + ")", "((x: " + first.plain + ") => " + second.plain + ")"}
	case 10:
		// User metadata over a union of primitives: metadata on every arm, so it goes.
		first, second := file.primitive(), file.primitive()
		return typePair{"(" + first.branded + " | " + second.branded + ") & {m?: 1}", "(" + first.plain + " | " + second.plain + ")"}
	case 11:
		// The same member merges into an object arm, so it stays.
		first, inner := file.primitive(), child()
		return typePair{"(" + first.branded + " | {a: " + inner.branded + "}) & {m?: 1}", "(" + first.plain + " | {a: " + inner.plain + "}) & {m?: 1}"}
	default:
		// A project alias: both sides name it, and the strip rewrites its declaration.
		inner := child()
		name := fmt.Sprintf("A%d", len(file.aliases))
		file.aliases = append(file.aliases, fmt.Sprintf("type %s = %s;\n", name, inner.branded))
		file.decls = append(file.decls, typePair{name, inner.plain})
		return typePair{name, name}
	}
}

// primitive draws a leaf whose plain type is a primitive or a literal.
func (file *fuzzFile) primitive() typePair {
	return primitiveLeaves[file.rng.Intn(len(primitiveLeaves))]
}

var primitiveLeaves = leafPairs[:9]

func randomStripFile(rng *rand.Rand) (string, string) {
	file := &fuzzFile{rng: rng}
	var declared []typePair
	for range 2 + rng.Intn(4) {
		declared = append(declared, file.draw(1+rng.Intn(3)))
	}
	var branded, plain strings.Builder
	branded.WriteString(header)
	for _, alias := range file.aliases {
		branded.WriteString(alias)
	}
	for index, pair := range declared {
		fmt.Fprintf(&branded, "export type D%d = %s;\n", index, pair.branded)
		fmt.Fprintf(&plain, "type P%d = %s;\n", index, pair.plain)
	}
	// Each alias's own plain twin, checked like a declaration.
	for index, pair := range file.decls {
		fmt.Fprintf(&plain, "type PA%d = %s;\n", index, pair.plain)
	}
	return branded.String(), plain.String()
}

// TestFuzz_StripMeansThePlainType: the stripped file type-checks, and every declaration is identical to the plain type
// it was drawn with. Replay with MION_FUZZ_SEED, widen with MION_FUZZ_ITER.
func TestFuzz_StripMeansThePlainType(t *testing.T) {
	if testing.Short() {
		t.Skip("randomized sweep skipped under -short")
	}
	seed, origin, err := testfixtures.FuzzSeed("metastrip")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(origin)
	rng := rand.New(rand.NewSource(seed))
	iterations := 20
	if raw := os.Getenv("MION_FUZZ_ITER"); raw != "" {
		if iterations, err = strconv.Atoi(raw); err != nil {
			t.Fatalf("MION_FUZZ_ITER: %v", err)
		}
	}
	for iteration := range iterations {
		branded, plain := randomStripFile(rng)
		stripped := strip(t, branded)
		if problem := plainMismatch(t, stripped+plain); problem != "" {
			t.Fatalf("seed %d iteration %d: %s\n--- source ---\n%s--- stripped ---\n%s--- plain ---\n%s", seed, iteration, problem, branded, stripped, plain)
		}
	}
}

// The oracle fires on an unstripped file: a brand is no plain type.
func TestFuzz_OracleRejectsABrand(t *testing.T) {
	source := header + "type A0 = TF.Email;\nexport type D0 = {a: A0};\n" + "type P0 = {a: string};\ntype PA0 = string;\n"
	if plainMismatch(t, source) == "" {
		t.Error("the oracle accepted a branded declaration")
	}
}

// plainMismatch type-checks source and compares each D<i> with P<i>, each A<i> with PA<i>; "" when all match.
func plainMismatch(t *testing.T, source string) string {
	t.Helper()
	var problem string
	withProgram(t, map[string]string{"main.ts": source, "temporal.d.ts": testfixtures.TemporalDTS}, func(prog *program.Program, typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
		for _, diagnostic := range compiler.Program_GetSemanticDiagnostics(prog.TS, context.Background(), sourceFile) {
			problem += fmt.Sprintf("type error TS%d at %d\n", ast.Diagnostic_Code(diagnostic), ast.Diagnostic_Loc(diagnostic).Pos())
		}
		aliases := map[string]*checker.Type{}
		for _, statement := range sourceFile.Statements.Nodes {
			if statement.Kind == ast.KindTypeAliasDeclaration {
				declaration := statement.AsTypeAliasDeclaration()
				aliases[declaration.Name().Text()] = checker.Checker_getTypeFromTypeNode(typeChecker, declaration.Type)
			}
		}
		for name, got := range aliases {
			want, isPair := aliases["P"+strings.TrimPrefix(name, "D")], strings.HasPrefix(name, "D")
			if !isPair {
				want, isPair = aliases["PA"+strings.TrimPrefix(name, "A")], strings.HasPrefix(name, "A")
			}
			if isPair && (want == nil || !checker.Checker_isTypeIdenticalTo(typeChecker, got, want)) {
				problem += fmt.Sprintf("%s is %s, not the plain type\n", name, typeChecker.TypeToString(got))
			}
		}
	})
	return problem
}
