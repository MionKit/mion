package resolver

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/builders"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

const registerPatternName = "registerFormatPattern"

// lostBuilderOptions reports the options a mion builder or registerFormatPattern does not take, when its result lost them:
// TypeScript picks a builder's overload without options, or fills them in from their widest type, and a pattern keeps only its own fields.
func (state scanState) lostBuilderOptions(file string, call *ast.Node, markers []injectMarker, arguments *ast.NodeList, argsCount int) []diagnostics.Diagnostic {
	if argsCount == 0 {
		return nil
	}
	if len(markers) == 0 {
		if builders.IsMarkerFunctionCall(state.scanChecker, call, registerPatternName, state.sess.marker) {
			return state.unknownOptions(file, arguments.Nodes[0], registerPatternName, schemadoc.PatternParams, "")
		}
		return nil
	}
	made := typeid.FormatAnnotationFromType(state.scanChecker, markers[0].typeArg)
	refusal := made.Refused()
	if markers[0].paramIndex >= argsCount && refusal == "" || !builders.IsMarkerBuilderCall(state.scanChecker, call, state.sess.marker) {
		return nil
	}
	for index, argument := range arguments.Nodes {
		if !state.isOptionsObject(argument) {
			continue
		}
		name, known := state.optionsOf(call, index, made)
		if found := state.unknownOptions(file, argument, name, known, refusal); found != nil {
			return found
		}
	}
	if idIndex := markers[0].paramIndex; idIndex < argsCount && state.isOptionsObject(arguments.Nodes[idIndex]) {
		return state.lostOptions(file, call, arguments.Nodes[idIndex], idIndex)
	}
	return nil
}

// lostOptions reports options in the place of the injected id: no overload with options took them.
func (state scanState) lostOptions(file string, call, options *ast.Node, index int) []diagnostics.Diagnostic {
	sourceFile := ast.GetSourceFileOfNode(call)
	callee := call.Expression()
	name := "`" + sourceFile.Text()[scanner.GetTokenPosOfNode(callee, sourceFile, false):callee.End()] + "`"
	message := name + " takes no options here, so none of them counts. Remove them"
	for _, signature := range state.scanChecker.GetSignaturesOfType(state.scanChecker.GetTypeAtLocation(callee), checker.SignatureKindCall) {
		if parameters := checker.Signature_parameters(signature); index < len(parameters)-1 && comptimeargs.IsCompTimeArgsParamNode(state.scanChecker, parameters[index], state.sess.marker) {
			message = name + " does not take these options, so none of them counts. Fix the error TypeScript reports on this call"
		}
	}
	return []diagnostics.Diagnostic{diagnostics.New(diagnostics.CodeFMTInvalidParams, textpos.NodeSite(file, sourceFile, options), message)}
}

// isOptionsObject is false for an id, which a wrapper may pass on, and for a schema.
func (state scanState) isOptionsObject(argument *ast.Node) bool {
	argumentType := state.scanChecker.GetTypeAtLocation(argument)
	if argumentType == nil || argumentType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 ||
		checker.IsTupleType(argumentType) || state.scanChecker.IsArrayType(argumentType) || builders.IsRunType(argumentType, state.sess.marker) {
		return false
	}
	_, _, isMarker := state.detectMarker(argumentType)
	return !isMarker
}

// unknownOptions prefers the refusal of the result when it names each unknown option: it may name more mistakes.
func (state scanState) unknownOptions(file string, argument *ast.Node, name string, known schemadoc.FormatParams, refusal string) []diagnostics.Diagnostic {
	reasons := typeid.FindUnknownOptions(state.scanChecker, state.scanChecker.GetTypeAtLocation(argument), known).Reasons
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

// optionsOf is the format the options at index are of, by its name in messages, and what it takes; nil when that argument holds no options.
func (state scanState) optionsOf(call *ast.Node, index int, made *reflection.FormatAnnotation) (string, schemadoc.FormatParams) {
	callee := state.scanChecker.GetTypeAtLocation(call.Expression())
	for _, signature := range state.scanChecker.GetSignaturesOfType(callee, checker.SignatureKindCall) {
		parameters := checker.Signature_parameters(signature)
		if index >= len(parameters)-1 || !comptimeargs.IsCompTimeArgsParamNode(state.scanChecker, parameters[index], state.sess.marker) {
			continue
		}
		_, result, _ := state.detectMarker(checker.Checker_getTypeOfSymbol(state.scanChecker, parameters[len(parameters)-1]))
		if annotation := typeid.FormatAnnotationFromType(state.scanChecker, result); annotation != nil && index == 0 {
			return schemadoc.FormatTypeName(&reflection.FormatAnnotation{Name: annotation.Name}), schemadoc.FormatParamsByName[annotation.Name]
		}
		// Generic over its element, so its brand has no name yet: `FormattedArrayFrom<T[], P>` is `formattedArray`.
		if result == nil || checker.Type_alias(result) == nil || index != len(parameters)-2 {
			continue
		}
		alias := checker.Type_alias(result).Symbol().Name
		if alias == "Transform" && made != nil {
			return "TF.transform", schemadoc.FormatParamsByName[made.Name]["transform"].Params
		}
		if name, ok := strings.CutSuffix(alias, "From"); ok {
			return "TF." + name, schemadoc.FormatParamsByName[strings.ToLower(name[:1])+name[1:]]
		}
	}
	return "", nil
}
