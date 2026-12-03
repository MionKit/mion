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

// TestRenderGrouped_StaticModule: a static module imports its called deps by binding, the run-types and core names
// its text uses, and its type names type-only, then exports its one function. No tuple, no registry.
func TestRenderGrouped_StaticModule(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "Eq2V_b", Static: true, ArgsText: "export function __rt_Eq2V_b(v: T_b): boolean{return typeof v === 'string'}\n",
		StaticTypeRefs: []string{"T_b"}})
	graph.Add(&Entry{Key: "Eq2V_unused", Static: true, ArgsText: "export function __rt_Eq2V_unused(v: T_u): boolean{return true}\n"})
	graph.Add(&Entry{Key: "swxg_a", Static: true, Deps: []string{"Eq2V_b", "Eq2V_unused"},
		ArgsText: "export function __rt_swxg_a(v: T_a, pth: RTValidationErrorPathSegment[] = [], er: RTValidationError[] = []): " +
			"RTValidationError[]{if (v instanceof RpcError) return er; if (!__rt_Eq2V_b(v.b)) er.push({expected: 'string', path: ['b']}); return er}\n",
		StaticTypeRefs: []string{"W_a", "T_a", "TP_a"}})
	out, err := RenderGrouped(graph, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	module := out["swxg_a"]
	for _, want := range []string{
		"import type {RTValidationError, RTValidationErrorPathSegment} from '@mionjs/run-types/static';",
		"import {RpcError} from '@mionjs/core';",
		"import {__rt_Eq2V_b} from 'rtmod:/Eq2V_b.js';",
		"import type {TP_a, T_a} from 'rtmod:/t/a.js';",
		"import type {W_a} from 'rtmod:/w/a.js';",
		"export function __rt_swxg_a(",
	} {
		if !strings.Contains(module, want) {
			t.Errorf("want `%s` in:\n%s", want, module)
		}
	}
	for _, ban := range []string{"Eq2V_unused", "utl", "init(", "export const"} {
		if strings.Contains(module, ban) {
			t.Errorf("`%s` must not appear in:\n%s", ban, module)
		}
	}
}

// TestRenderGrouped_StaticCycle: two static modules that call each other both render, each importing the other.
func TestRenderGrouped_StaticCycle(t *testing.T) {
	graph := Graph{}
	graph.Add(&Entry{Key: "Eq2V_a", Static: true, Deps: []string{"Eq2V_b"},
		ArgsText: "export function __rt_Eq2V_a(v: T_a): boolean{return v.b === null || __rt_Eq2V_b(v.b)}\n", StaticTypeRefs: []string{"T_a"}})
	graph.Add(&Entry{Key: "Eq2V_b", Static: true, Deps: []string{"Eq2V_a"},
		ArgsText: "export function __rt_Eq2V_b(v: T_b): boolean{return v.a === null || __rt_Eq2V_a(v.a)}\n", StaticTypeRefs: []string{"T_b"}})
	out, err := RenderGrouped(graph, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out["Eq2V_a"], "import {__rt_Eq2V_b} from 'rtmod:/Eq2V_b.js';") ||
		!strings.Contains(out["Eq2V_b"], "import {__rt_Eq2V_a} from 'rtmod:/Eq2V_a.js';") {
		t.Errorf("each module of a cycle imports the other:\n%s\n%s", out["Eq2V_a"], out["Eq2V_b"])
	}
}
