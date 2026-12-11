package convert_test

// Temporary differential recorder for the typeprint refactor: with MION_PRINT_PARITY=<dir>, every source set a test
// compiles writes every printer's output to <dir>/<hash>.txt, so two runs (old printer, new printer) diff byte for byte.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

var parityRecording bool

// recordPrintParity records sources once per distinct set when MION_PRINT_PARITY names a directory.
func recordPrintParity(t testing.TB, sources map[string]string) {
	dir := os.Getenv("MION_PRINT_PARITY")
	if dir == "" || parityRecording {
		return
	}
	parityRecording = true
	defer func() { parityRecording = false }()
	rels := make([]string, 0, len(sources))
	for rel := range sources {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	digest := sha256.New()
	for _, rel := range rels {
		fmt.Fprintf(digest, "%s\x00%s\x00", rel, sources[rel])
	}
	path := filepath.Join(dir, hex.EncodeToString(digest.Sum(nil))[:20]+".txt")
	if _, err := os.Stat(path); err == nil {
		return
	}
	var out strings.Builder
	for _, rel := range rels {
		fmt.Fprintf(&out, "=== source %s\n%s\n", rel, sources[rel])
	}
	recordConversions(t, sources, rels, &out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("parity dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
		t.Fatalf("parity write: %v", err)
	}
}

func recordConversions(t testing.TB, sources map[string]string, rels []string, out *strings.Builder) {
	prog, session, cwd := setupConvert(t, sources)
	defer session.Close()
	absFiles := make([]string, 0, len(rels))
	for _, rel := range rels {
		absFiles = append(absFiles, tspath.ResolvePath(cwd, rel))
	}
	strip := func(text string) string { return strings.ReplaceAll(text, cwd, "<cwd>") }
	set, setErr := convert.BuildSet(prog, session.Checker(), session.Cache(), session.MarkerOptions(), absFiles)
	if setErr != nil {
		fmt.Fprintf(out, "=== BuildSet error: %s\n", strip(setErr.Error()))
	}
	for _, target := range []convert.Target{convert.TargetType, convert.TargetBuilders} {
		for _, withSet := range []bool{true, false} {
			for index, absPath := range absFiles {
				runSet := set
				if !withSet {
					runSet = nil
				}
				result, convertErr := convert.ConvertFile(prog, session.Checker(), session.Cache(), session.MarkerOptions(), absPath, convert.Options{Target: target}, runSet)
				fmt.Fprintf(out, "=== convert target=%v set=%v %s\n", target, withSet, rels[index])
				if convertErr != nil {
					fmt.Fprintf(out, "error: %s\n", strip(convertErr.Error()))
					continue
				}
				out.WriteString(result.Output + "\n")
				for _, diag := range result.Diags {
					fmt.Fprintf(out, "diag %s %v %s [%s]: %s\n", diag.Code, diag.Severity, strip(diag.File), diag.Decl, strip(diag.Message))
				}
			}
		}
	}
	cache := session.Cache()
	nodes := cache.NodesView()
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	recordNodePrints(cache.NodeByID, ids, out)
}

// recordNodePrints prints every node through the api-types, T and W printers.
func recordNodePrints(resolve func(id string) *reflection.RunType, ids []string, out *strings.Builder) {
	declPrinter := convert.NewDeclPrinter(resolve)
	typePrinter := convert.NewTypeModulePrinter(resolve)
	type wireVariant struct {
		name string
		gen  *typefunctions.CloneWireTypeGen
	}
	var wires []wireVariant
	for _, fixedTuples := range []bool{false, true} {
		for _, scriptc := range []bool{false, true} {
			gen := typefunctions.NewCloneWireTypeGen(resolve, typefunctions.RenderOpts{FixedTuples: fixedTuples, Scriptc: scriptc})
			wires = append(wires, wireVariant{name: fmt.Sprintf("W ft=%v sc=%v", fixedTuples, scriptc), gen: gen})
		}
	}
	moduleText := func(printer *convert.DeclPrinter, node *reflection.RunType) string {
		text, imports, err := printer.TypeModuleText(node)
		if err != nil {
			return "error: " + err.Error()
		}
		return text + " | imports " + strings.Join(imports, " ; ")
	}
	for _, id := range ids {
		node := resolve(id)
		if node == nil || node.IsStatic {
			// A static member's id can vary between runs, and no printer prints it.
			continue
		}
		fmt.Fprintf(out, "=== node %s kind %d\n", id, node.Kind)
		declText, declErr := declPrinter.TypeToString(node)
		if declErr != nil {
			declText = "error: " + declErr.Error()
		}
		fmt.Fprintf(out, "decl: %s\n", declText)
		fmt.Fprintf(out, "T: %s\n", moduleText(typePrinter, node))
		for _, wire := range wires {
			wireText, wireErr := wire.gen.Text(node)
			if wireErr != nil {
				wireText = "error: " + wireErr.Error()
			} else {
				// A wire type needs no format import.
				wireText += " | imports "
			}
			fmt.Fprintf(out, "%s: %s\n", wire.name, wireText)
		}
	}
	out.WriteString("=== decls\n")
	for _, decl := range declPrinter.Decls() {
		fmt.Fprintf(out, "%s %d %s %s\n%s\n", decl.Key, decl.Kind, decl.Name, decl.NodeID, decl.Body)
	}
	fmt.Fprintf(out, "=== format imports\n%s\n", strings.Join(declPrinter.FormatImports(), "\n"))
}

// TestPrintParity_Fixtures records the shared testfixtures sources, each beside the temporal ambient.
func TestPrintParity_Fixtures(t *testing.T) {
	if os.Getenv("MION_PRINT_PARITY") == "" {
		t.Skip("MION_PRINT_PARITY unset")
	}
	root := filepath.Dir(testfixtures.Repo("x"))
	root = filepath.Join(root, "..", "..")
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".d.ts") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		recordPrintParity(t, map[string]string{"main.ts": string(content), "temporal.d.ts": testfixtures.TemporalDTS})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
