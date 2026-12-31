package resolver

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/builders"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

const registerPatternName = "registerFormatPattern"

// unknownBuilderOptions reports the options a mion builder or registerFormatPattern does not know, when its result lost them:
// TypeScript picks a builder's overload without options, or fills them in from their widest type, and a pattern keeps only its own fields.
func (state scanState) unknownBuilderOptions(file string, call *ast.Node, markers []injectMarker, arguments *ast.NodeList, argsCount int) []diagnostics.Diagnostic {
	if argsCount == 0 {
		return nil
	}
	if len(markers) == 0 {
		if state.isMarkerFunction(call, registerPatternName) {
			return state.unknownOptions(file, arguments.Nodes[0], registerPatternName, schemadoc.PatternParams, "")
		}
		return nil
	}
	refusal := typeid.FormatAnnotationFromType(state.scanChecker, markers[0].typeArg).Refused()
	if markers[0].paramIndex >= argsCount && refusal == "" || !builders.IsMarkerBuilderCall(state.scanChecker, call, state.sess.marker) {
		return nil
	}
	for index, argument := range arguments.Nodes {
		name := state.optionsFormatName(call, index)
		if name == "" {
			continue
		}
		if found := state.unknownOptions(file, argument, schemadoc.FormatTypeName(&reflection.FormatAnnotation{Name: name}), schemadoc.FormatParamsByName[name], refusal); found != nil {
			return found
		}
	}
	return nil
}

// unknownOptions prefers the refusal of the result when it names each unknown option: it may name more mistakes.
func (state scanState) unknownOptions(file string, argument *ast.Node, name string, known schemadoc.FormatParams, refusal string) []diagnostics.Diagnostic {
	reasons := typeid.UnknownOptionReasons(state.scanChecker, state.scanChecker.GetTypeAtLocation(argument), known)
	if len(reasons) == 0 {
		return nil
	}
	message := typeid.OptionMistakes(name, reasons)
	if !slices.ContainsFunc(reasons, func(reason string) bool { return !strings.Contains(refusal, reason) }) {
		message = refusal
	}
	site := textpos.NodeSite(file, ast.GetSourceFileOfNode(argument), argument)
	return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeFMTInvalidParams, site, message)}
}

// optionsFormatName is the format the options at index give, empty when that argument holds no options.
func (state scanState) optionsFormatName(call *ast.Node, index int) string {
	callee := state.scanChecker.GetTypeAtLocation(call.Expression())
	for _, signature := range state.scanChecker.GetSignaturesOfType(callee, checker.SignatureKindCall) {
		parameters := checker.Signature_parameters(signature)
		if index >= len(parameters)-1 || !comptimeargs.IsCompTimeArgsParamNode(state.scanChecker, parameters[index], state.sess.marker) {
			continue
		}
		_, result, _ := state.detectMarker(checker.Checker_getTypeOfSymbol(state.scanChecker, parameters[len(parameters)-1]))
		if annotation := typeid.FormatAnnotationFromType(state.scanChecker, result); annotation != nil && index == 0 {
			return annotation.Name
		}
		// Generic over its element, so its brand has no name yet: `FormattedArrayFrom<T[], P>` is `formattedArray`.
		if result == nil || checker.Type_alias(result) == nil || index != len(parameters)-2 {
			continue
		}
		if name, ok := strings.CutSuffix(checker.Type_alias(result).Symbol().Name, "From"); ok {
			return strings.ToLower(name[:1]) + name[1:]
		}
	}
	return ""
}

func (state scanState) isMarkerFunction(call *ast.Node, name string) bool {
	symbol := state.scanChecker.GetSymbolAtLocation(call.Expression())
	if symbol == nil {
		return false
	}
	symbol = comptimeargs.ResolveImportAlias(state.scanChecker, symbol)
	return symbol.Name == name && state.sess.marker.DeclaredInMarkerPackage(symbol)
}
