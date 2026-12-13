package resolver

import (
	"math"
	"strconv"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// dataOnlyDepthOption is the factory option that sets the depth of the `DataOnly<T, D>` the call returns.
const dataOnlyDepthOption = "dataOnlyDepth"

// siteDataOnlyDepth reads the `D` the call's signature resolved to, so `<User, 14>` alone and `{dataOnlyDepth: 14}`
// give the same depth as the returned type; 0 when the call has no such option. A written literal outside 1 to
// MaxDataOnlyDepth is data-only-depth-out-of-range.
func (state scanState) siteDataOnlyDepth(file string, call *ast.Node, lastIndex, argsCount int) (int, []diagnostics.Diagnostic) {
	var diags []diagnostics.Diagnostic
	eachOptionProperty(state.scanChecker, call, lastIndex, argsCount, func(name string, initializer *ast.Node) {
		if name != dataOnlyDepthOption || initializer == nil {
			return
		}
		text, ok := numericLiteralText(initializer)
		if !ok {
			return
		}
		if value, err := strconv.ParseFloat(text, 64); err == nil && value >= 1 && value <= reflection.MaxDataOnlyDepth && value == math.Trunc(value) {
			return
		}
		if sourceFile := ast.GetSourceFileOfNode(initializer); sourceFile != nil {
			diags = append(diags, diagnostics.New(diagnostics.CodeDataOnlyDepthOutOfRange, textpos.NodeSite(file, sourceFile, initializer), text, strconv.Itoa(reflection.MaxDataOnlyDepth)))
		}
	})
	return resolvedDataOnlyDepth(state.scanChecker, call, lastIndex), diags
}

// resolvedDataOnlyDepth is the number literal type of `dataOnlyDepth` on the options parameter of the resolved signature.
func resolvedDataOnlyDepth(typeChecker *checker.Checker, call *ast.Node, lastIndex int) int {
	if typeChecker == nil || lastIndex == 0 || call.Kind != ast.KindCallExpression {
		return 0
	}
	signature := checker.Checker_getResolvedSignature(typeChecker, call, nil, 0)
	if signature == nil || len(signature.Parameters()) < lastIndex {
		return 0
	}
	optionsType := typeChecker.GetNonNullableType(checker.Checker_getTypeOfSymbol(typeChecker, signature.Parameters()[lastIndex-1]))
	if optionsType == nil {
		return 0
	}
	property := checker.Checker_getPropertyOfType(typeChecker, optionsType, dataOnlyDepthOption)
	if property == nil {
		return 0
	}
	depthType := typeChecker.GetNonNullableType(checker.Checker_getTypeOfSymbol(typeChecker, property))
	if depthType == nil || checker.Type_flags(depthType)&checker.TypeFlagsNumberLiteral == 0 {
		return 0
	}
	// tsgo keeps a number literal as its text, as comptimeargs.TypeLiteralValue reads it.
	depth, err := strconv.Atoi(typeChecker.TypeToString(depthType))
	if err != nil || depth < 1 || depth > reflection.MaxDataOnlyDepth {
		return 0
	}
	return depth
}
