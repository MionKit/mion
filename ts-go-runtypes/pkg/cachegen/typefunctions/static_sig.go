package typefunctions

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// staticParam is one parameter of a static function: its TS type (`%T`, `%W`, `%WP` stand for the root's
// data, wire and parse types) and the default that makes it optional to callers.
type staticParam struct {
	tsType  string
	initial string
}

// staticSignature is one family's plain typed function shape in emitMode static. A refused family names the
// code that stops a static build when its body is live; its identity entries are still written.
type staticSignature struct {
	params []staticParam
	result string
	// identity is the body of the family's noop entry.
	identity string
	refused  string
}

var (
	staticValidate = staticSignature{params: []staticParam{{tsType: "%T"}}, result: "boolean", identity: "return true"}
	staticErrors   = staticSignature{
		params: []staticParam{
			{tsType: "%T"},
			{tsType: "RTValidationErrorPathSegment[]", initial: "[]"},
			{tsType: "RTValidationError[]", initial: "[]"},
		},
		result:   "RTValidationError[]",
		identity: "return er",
	}
	staticSameType = staticSignature{params: []staticParam{{tsType: "%T"}}, result: "%T", identity: "return v"}
	staticPrepare  = staticSignature{params: []staticParam{{tsType: "%T"}}, result: "%W", identity: "return v"}
	staticRestore  = staticSignature{params: []staticParam{{tsType: "%WP"}}, result: "%T", identity: "return v"}
	staticEncoder  = staticSignature{params: []staticParam{{tsType: "%T"}}, result: "string", identity: "return JSON.stringify(v)"}
	staticDecoder  = staticSignature{params: []staticParam{{tsType: "string"}}, result: "%T", identity: "return JSON.parse(v) as %WP"}
	staticSchema   = staticSignature{result: "JsonSchema"}
)

func staticRefused(code string) staticSignature {
	return staticSignature{params: []staticParam{{tsType: "%T"}}, result: "%T", identity: "return v", refused: code}
}

// staticSignatures maps every family tag to its static shape or the code refusing it;
// TestStaticSignature_EveryFamilyHasARow pins the coverage.
var staticSignatures = map[string]staticSignature{
	"val": staticValidate, "vuk": staticValidate,
	"verr": staticErrors, "veuk": staticErrors,
	// Listing undeclared keys of a typed object is a runtime-typed read; a type with no declared keys passes.
	"vst":  withRefusal(staticValidate, diagnostics.CodeUnknownKeysStaticStrict),
	"vest": withRefusal(staticErrors, diagnostics.CodeUnknownKeysStaticStrict),
	"ruk":  staticSameType, "ruks": staticSameType, "rukr": staticSameType, "fmt": staticSameType,
	"pjs": staticPrepare, "rjs": staticRestore,
	"jeCL": staticEncoder, "jdCL": staticDecoder,
	"jsc": staticSchema,
	// A typed record cannot change a member's type in place, and the compact wire is not printed.
	"pj": staticRefused(diagnostics.CodeJsonPrepareStaticStrategy), "jeMU": staticRefused(diagnostics.CodeJsonPrepareStaticStrategy),
	"cj": staticRefused(diagnostics.CodeJsonPrepareStaticStrategy), "jeCO": staticRefused(diagnostics.CodeJsonPrepareStaticStrategy),
	"rj": staticRefused(diagnostics.CodeJsonRestoreStaticStrategy), "jdMU": staticRefused(diagnostics.CodeJsonRestoreStaticStrategy),
	"cjr": staticRefused(diagnostics.CodeJsonRestoreStaticStrategy), "jdCO": staticRefused(diagnostics.CodeJsonRestoreStaticStrategy),
	"csr": staticRefused(diagnostics.CodeJsonPrepareStaticClassSerializer),
}

func withRefusal(sig staticSignature, code string) staticSignature {
	sig.refused = code
	return sig
}

func staticSignatureFor(tag string) (staticSignature, bool) {
	sig, ok := staticSignatures[tag]
	return sig, ok
}

// staticTypes are the root's type names a static signature's placeholders spell.
type staticTypes struct {
	data, wire, parse string
}

func rootStaticTypes(typeID string, fixedForm bool) staticTypes {
	data := constants.TypeRefPrefix + typeID
	if fixedForm {
		data = constants.TypeParamsRefPrefix + typeID
	}
	return staticTypes{data: data, wire: constants.WireRefPrefix + typeID, parse: constants.WireParseRefPrefix + typeID}
}

func (types staticTypes) spell(text string) string {
	text = strings.ReplaceAll(text, "%WP", types.parse)
	text = strings.ReplaceAll(text, "%W", types.wire)
	return strings.ReplaceAll(text, "%T", types.data)
}

// StaticBinding is the name a static module exports its function under, and every caller imports it by.
func StaticBinding(key string) string {
	return entrymodules.BindingName(entrymodules.ModuleName(key, entrymodules.KindTypeFn))
}

// staticParamList renders a static function's parameter list over argNames, the emitter's names by position. A
// parameter body never reads takes a leading `_`, which the strictest `noUnusedParameters` accepts.
func staticParamList(sig staticSignature, types staticTypes, argNames []string, body string) string {
	parts := make([]string, 0, len(sig.params))
	for index, param := range sig.params {
		name := "v"
		if index < len(argNames) {
			name = argNames[index]
		}
		if !readsName(body, name) {
			name = "_" + name
		}
		part := name + ": " + types.spell(param.tsType)
		if param.initial != "" {
			part += " = " + param.initial
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

// staticParamType types the parameter named name in a static context function, empty when the signature has none.
func staticParamType(sig staticSignature, types staticTypes, argNames []string, name string) string {
	for index, argName := range argNames {
		if argName == name && index < len(sig.params) {
			return types.spell(sig.params[index].tsType)
		}
	}
	return ""
}

// renderStaticFunction writes `function <binding>(<params>): <result>{<body>}`.
func renderStaticFunction(binding string, sig staticSignature, types staticTypes, argNames []string, body string) string {
	return "function " + binding + "(" + staticParamList(sig, types, argNames, body) + "): " + types.spell(sig.result) + "{" + body + "}"
}

// readsName reports code naming name outside a property access and a quoted string.
func readsName(code, name string) bool {
	for _, ident := range identifiersIn(code) {
		if ident == name {
			return true
		}
	}
	return false
}
