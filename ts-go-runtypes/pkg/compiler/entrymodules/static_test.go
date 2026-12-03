package entrymodules

import (
	"strings"
	"testing"
)

// TestRenderGrouped_StaticFormatNamespaces: a static body that spells a format type (`TF.String<…>`) imports the
// formats namespace type-only; one that spells none imports nothing for it.
func TestRenderGrouped_StaticFormatNamespaces(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "mzca_a", Static: true, ArgsText: "function ctxFn0(v: TF.String<{transform: {trim: true}}>){v = v.trim(); return v};\nexport function __rt_mzca_a(v: string): string{return v}\n"})
	graph.Add(&Entry{Key: "mzca_b", Static: true, ArgsText: "export function __rt_mzca_b(v: string): string{return v}\n"})
	out, err := RenderGrouped(graph, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	const formats = "import type * as TF from '@mionjs/run-types/formats';"
	if strings.Count(out["mzca_a"], formats) != 1 {
		t.Errorf("a body spelling TF. imports the namespace once:\n%s", out["mzca_a"])
	}
	if strings.Contains(out["mzca_b"], formats) || strings.Contains(out["mzca_a"], "TFT") {
		t.Errorf("no namespace a body does not spell:\n%s\n%s", out["mzca_a"], out["mzca_b"])
	}
}
