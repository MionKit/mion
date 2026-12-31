package comptimeargs

// Type-channel twin of the AST literal readers (values.go): a comptime arg can also arrive as a
// LITERAL TYPE (`FormatString<{maxLength: 5}>`), where tsgo has already resolved every alias /
// typeof / generic, so there is nothing to ref-resolve or operator-check and literalness IS a type
// flag. Domain policy stays with the caller through TypeValueOptions.

import (
	"fmt"
	"strconv"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// TypeValueOptions parameterizes the type-literal walk.
type TypeValueOptions struct {
	// PropertyOverride intercepts every object property at every nesting level BEFORE the generic
	// literal read; return (value, true) to supply the value from elsewhere. typeid recovers
	// `typeof p` pattern bundles from the declaring AST this way, a regex source having no type to
	// ride.
	PropertyOverride func(path string, symbol *ast.Symbol) (any, bool)
	// NonLiteralFallback renders a type the walk can't read as a literal (unions, template literals,
	// plain `number`, a list of unknown length, …); nil yields nil. path is where it sits, as in `allowedValues.val`.
	NonLiteralFallback func(path string, tsType *checker.Type) any
}

// TypeLiteralObject collects an object-literal type's literal-valued properties. A zero-param `{}`
// answers nil, for compactness, and a property set to `undefined` counts as left out.
func TypeLiteralObject(typeChecker *checker.Checker, objectType *checker.Type, opts TypeValueOptions) map[string]any {
	return typeLiteralObject(typeChecker, objectType, opts, "")
}

func typeLiteralObject(typeChecker *checker.Checker, objectType *checker.Type, opts TypeValueOptions, path string) map[string]any {
	if objectType == nil {
		return nil
	}
	properties := typeChecker.GetPropertiesOfType(objectType)
	out := make(map[string]any, len(properties))
	for _, symbol := range properties {
		propertyType := typeChecker.GetTypeOfSymbol(symbol)
		if propertyType != nil && propertyType.Flags()&checker.TypeFlagsUndefined != 0 {
			continue
		}
		propertyPath := symbol.Name
		if path != "" {
			propertyPath = path + "." + symbol.Name
		}
		if opts.PropertyOverride != nil {
			if value, ok := opts.PropertyOverride(propertyPath, symbol); ok {
				out[symbol.Name] = value
				continue
			}
		}
		out[symbol.Name] = typeLiteralValue(typeChecker, propertyType, opts, propertyPath)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// TypeLiteralValue extracts a Go value from a literal-typed *checker.Type: string / number /
// boolean / bigint literals, tuples, and nested object literals. Anything else goes through
// opts.NonLiteralFallback.
func TypeLiteralValue(typeChecker *checker.Checker, tsType *checker.Type, opts TypeValueOptions) any {
	return typeLiteralValue(typeChecker, tsType, opts, "")
}

func typeLiteralValue(typeChecker *checker.Checker, tsType *checker.Type, opts TypeValueOptions, path string) any {
	if tsType == nil {
		return nil
	}
	flags := tsType.Flags()
	switch {
	case flags&checker.TypeFlagsStringLiteral != 0:
		if value, ok := tsType.AsLiteralType().Value().(string); ok {
			return value
		}
	case flags&checker.TypeFlagsNumberLiteral != 0:
		// The value, not TypeToString: an enum member prints as its name (`Limits.Max`).
		raw := fmt.Sprint(tsType.AsLiteralType().Value())
		if value, err := strconv.ParseFloat(raw, 64); err == nil {
			return value
		}
		return raw
	case flags&checker.TypeFlagsBooleanLiteral != 0:
		return typeChecker.TypeToString(tsType) == "true"
	case flags&checker.TypeFlagsBigIntLiteral != 0:
		return typeChecker.TypeToString(tsType)
	case flags&checker.TypeFlagsObject != 0:
		// Checked before the object-recursion branch: a tuple is also flagged TypeFlagsObject.
		if checker.IsTupleType(tsType) && checker.TupleType_combinedFlags(tsType.TargetTupleType())&(checker.ElementFlagsOptional|checker.ElementFlagsVariable) == 0 {
			elements := typeChecker.GetTypeArguments(tsType)
			out := make([]any, 0, len(elements))
			for index, element := range elements {
				out = append(out, typeLiteralValue(typeChecker, element, opts, fmt.Sprintf("%s[%d]", path, index)))
			}
			return out
		}
		// Its values are unknown, and the walk below would read its methods.
		if checker.IsTupleType(tsType) || typeChecker.IsArrayType(tsType) {
			break
		}
		// Empty objects come back nil, so callers' canonical keys stay compact (`k=null`, not `k={}`).
		return typeLiteralObject(typeChecker, tsType, opts, path)
	}
	if opts.NonLiteralFallback != nil {
		return opts.NonLiteralFallback(path, tsType)
	}
	return nil
}

// IsTypeReadableValue reports whether the walk above can read tsType WHOLE, off the type alone. A
// value whose type answers yes needs no runtime evaluation, which is what lets a CALL producing one
// (registerFormatPattern → FormatPattern<{source: '…', …}>) stand as a compile-time literal. A
// widened field (`source: string`) answers no: there the value really would be lost.
func IsTypeReadableValue(typeChecker *checker.Checker, tsType *checker.Type) bool {
	return isTypeReadableValue(typeChecker, tsType, 0)
}

func isTypeReadableValue(typeChecker *checker.Checker, tsType *checker.Type, depth int) bool {
	if typeChecker == nil || tsType == nil || depth > DepthCap {
		return false
	}
	flags := tsType.Flags()
	switch {
	case flags&(checker.TypeFlagsStringLiteral|checker.TypeFlagsNumberLiteral|checker.TypeFlagsBooleanLiteral|checker.TypeFlagsBigIntLiteral) != 0:
		return true
	case flags&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
		return true
	case flags&checker.TypeFlagsUnion != 0:
		// The only union that survives is optionality (`'x' | undefined`), which strips to its single
		// readable member; `boolean` and literal unions strip to themselves and stop here.
		nonNullable := typeChecker.GetNonNullableType(tsType)
		return nonNullable != tsType && isTypeReadableValue(typeChecker, nonNullable, depth+1)
	case flags&checker.TypeFlagsObject == 0:
		return false
	}
	if checker.IsTupleType(tsType) {
		for _, element := range typeChecker.GetTypeArguments(tsType) {
			if !isTypeReadableValue(typeChecker, element, depth+1) {
				return false
			}
		}
		return true
	}
	properties := typeChecker.GetPropertiesOfType(tsType)
	// An empty object carries no value to read, so it is never "readable whole".
	if len(properties) == 0 {
		return false
	}
	for _, symbol := range properties {
		if !isTypeReadableValue(typeChecker, typeChecker.GetTypeOfSymbol(symbol), depth+1) {
			return false
		}
	}
	return true
}
