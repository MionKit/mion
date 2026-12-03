package apimeta

import (
	"strconv"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
)

// Types lose JS spread order (tsgo sorts properties by declaration), so the build reads a level's key order from the
// expression that builds it. Known limit: an object mutated after its declaration is not seen.

// OrderedLevel is a routes object's keys in JS order, each with the expression its value comes from.
type OrderedLevel struct {
	Keys   []string
	Values map[string]*ast.Node
}

// set mirrors a JS object write: a repeated key keeps its first position and takes the last value.
func (level *OrderedLevel) set(key string, value *ast.Node) {
	if _, seen := level.Values[key]; !seen {
		level.Keys = append(level.Keys, key)
	}
	level.Values[key] = value
}

// ReadOrder reads the key order of the routes object an expression builds; problem says why it cannot.
func ReadOrder(typeChecker *checker.Checker, expression *ast.Node) (*OrderedLevel, string) {
	reader := &orderReader{typeChecker: typeChecker, visiting: map[*ast.Node]bool{}}
	level := &OrderedLevel{Values: map[string]*ast.Node{}}
	if problem := reader.visit(expression, level); problem != "" {
		return nil, problem
	}
	return level, ""
}

type orderReader struct {
	typeChecker *checker.Checker
	// visiting guards a const that spreads itself through an import cycle.
	visiting map[*ast.Node]bool
}

// orderExpressionKinds names each expression kind the reader knows: "arm:" kinds are read, the rest refused.
var orderExpressionKinds = map[ast.Kind]string{
	ast.KindObjectLiteralExpression:       "arm:visitObjectLiteral",
	ast.KindIdentifier:                    "arm:visitIdentifier",
	ast.KindShorthandPropertyAssignment:   "arm:visitShorthand",
	ast.KindParenthesizedExpression:       "arm:unwrap",
	ast.KindAsExpression:                  "arm:unwrap",
	ast.KindSatisfiesExpression:           "arm:unwrap",
	ast.KindNonNullExpression:             "arm:unwrap",
	ast.KindTypeAssertionExpression:       "arm:unwrap",
	ast.KindCallExpression:                "refused: a call result",
	ast.KindConditionalExpression:         "refused: a conditional",
	ast.KindPropertyAccessExpression:      "refused: a property access",
	ast.KindElementAccessExpression:       "refused: an element access",
	ast.KindBinaryExpression:              "refused: a computed value",
	ast.KindAwaitExpression:               "refused: an awaited value",
	ast.KindNewExpression:                 "refused: a constructed value",
	ast.KindArrayLiteralExpression:        "refused: not an object",
	ast.KindFunctionExpression:            "refused: not an object",
	ast.KindArrowFunction:                 "refused: not an object",
	ast.KindTaggedTemplateExpression:      "refused: a call result",
	ast.KindNoSubstitutionTemplateLiteral: "refused: not an object",
	ast.KindTemplateExpression:            "refused: not an object",
	ast.KindClassExpression:               "refused: not an object",
	ast.KindNumericLiteral:                "refused: not an object",
	ast.KindBigIntLiteral:                 "refused: not an object",
	ast.KindStringLiteral:                 "refused: not an object",
	ast.KindRegularExpressionLiteral:      "refused: not an object",
	ast.KindTrueKeyword:                   "refused: not an object",
	ast.KindFalseKeyword:                  "refused: not an object",
	ast.KindNullKeyword:                   "refused: not an object",
	ast.KindThisKeyword:                   "refused: `this`",
	ast.KindDeleteExpression:              "refused: a computed value",
	ast.KindTypeOfExpression:              "refused: a computed value",
	ast.KindVoidExpression:                "refused: a computed value",
	ast.KindPrefixUnaryExpression:         "refused: a computed value",
	ast.KindPostfixUnaryExpression:        "refused: a computed value",
	ast.KindYieldExpression:               "refused: a yielded value",
	ast.KindSpreadElement:                 "refused: a spread argument",
	ast.KindExpressionWithTypeArguments:   "refused: an instantiation expression",
	ast.KindMetaProperty:                  "refused: a property access",
}

// visit is the one dispatch over the expression kinds a routes object can be written with.
func (reader *orderReader) visit(expression *ast.Node, level *OrderedLevel) string {
	if expression == nil {
		return "no expression"
	}
	switch expression.Kind {
	case ast.KindObjectLiteralExpression:
		return reader.visitObjectLiteral(expression, level)
	case ast.KindIdentifier:
		return reader.visitIdentifier(expression, level)
	case ast.KindShorthandPropertyAssignment:
		return reader.visitShorthand(expression, level)
	case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindNonNullExpression, ast.KindTypeAssertionExpression:
		return reader.visit(expression.Expression(), level)
	}
	if row, known := orderExpressionKinds[expression.Kind]; known {
		return row[len("refused: "):]
	}
	return "an expression of kind " + expression.Kind.String()
}

func (reader *orderReader) visitObjectLiteral(expression *ast.Node, level *OrderedLevel) string {
	for _, property := range expression.AsObjectLiteralExpression().Properties.Nodes {
		switch property.Kind {
		case ast.KindPropertyAssignment:
			key, problem := reader.propertyKey(property.Name())
			if problem != "" {
				return problem
			}
			level.set(key, property.AsPropertyAssignment().Initializer)
		case ast.KindShorthandPropertyAssignment:
			level.set(property.Name().Text(), property)
		case ast.KindSpreadAssignment:
			spread := &OrderedLevel{Values: map[string]*ast.Node{}}
			if problem := reader.visit(property.Expression(), spread); problem != "" {
				return problem
			}
			for _, key := range spread.Keys {
				level.set(key, spread.Values[key])
			}
		default:
			return "a method or accessor in the object"
		}
	}
	return ""
}

// propertyKey reads a written key, or a computed one whose type is a single string or number literal.
func (reader *orderReader) propertyKey(name *ast.Node) (string, string) {
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return name.Text(), ""
	case ast.KindNumericLiteral:
		return jsNumberKey(name.Text()), ""
	case ast.KindComputedPropertyName:
		keyType := reader.typeChecker.GetTypeAtLocation(name.Expression())
		switch value := comptimeargs.TypeLiteralValue(reader.typeChecker, keyType, comptimeargs.TypeValueOptions{}).(type) {
		case string:
			return value, ""
		case float64:
			return strconv.FormatFloat(value, 'f', -1, 64), ""
		}
		return "", "a computed key that is not a literal"
	}
	return "", "a key of kind " + name.Kind.String()
}

// jsNumberKey is the string JS makes of a numeric literal key.
func jsNumberKey(text string) string {
	if value, err := strconv.ParseFloat(text, 64); err == nil {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return text
}

func (reader *orderReader) visitIdentifier(expression *ast.Node, level *OrderedLevel) string {
	return reader.visitSymbol(reader.typeChecker.GetSymbolAtLocation(expression), expression.Text(), level)
}

func (reader *orderReader) visitShorthand(expression *ast.Node, level *OrderedLevel) string {
	symbol := checker.Checker_GetShorthandAssignmentValueSymbol(reader.typeChecker, expression)
	return reader.visitSymbol(symbol, expression.Name().Text(), level)
}

// visitSymbol follows imports and aliases to a `const` with an initializer.
func (reader *orderReader) visitSymbol(symbol *ast.Symbol, name string, level *OrderedLevel) string {
	if symbol == nil {
		return "`" + name + "` does not resolve"
	}
	if resolved := checker.SkipAlias(symbol, reader.typeChecker); resolved != nil {
		symbol = resolved
	}
	declaration := symbol.ValueDeclaration
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration {
		return "`" + name + "` is not a const with an initializer"
	}
	initializer := declaration.Initializer()
	list := declaration.Parent
	if initializer == nil || list == nil || list.Kind != ast.KindVariableDeclarationList || list.Flags&ast.NodeFlagsConst == 0 {
		return "`" + name + "` is not a const with an initializer"
	}
	if reader.visiting[declaration] {
		return "`" + name + "` spreads itself"
	}
	reader.visiting[declaration] = true
	defer delete(reader.visiting, declaration)
	return reader.visit(initializer, level)
}

// IsFreshObject: the value is an object literal, written in place or as the initializer of a const it names.
// `markOnDemand` keys on the object itself, so a spread copy of a marked definition is never on demand at runtime.
func IsFreshObject(typeChecker *checker.Checker, value *ast.Node) bool {
	for range maxConstHops {
		if value == nil {
			return false
		}
		var symbol *ast.Symbol
		if value.Kind == ast.KindShorthandPropertyAssignment {
			symbol = checker.Checker_GetShorthandAssignmentValueSymbol(typeChecker, value)
		} else {
			value = ast.SkipOuterExpressions(value, ast.OEKAll)
			if value.Kind == ast.KindObjectLiteralExpression {
				return true
			}
			if value.Kind != ast.KindIdentifier {
				return false
			}
			symbol = typeChecker.GetSymbolAtLocation(value)
		}
		if symbol == nil {
			return false
		}
		if resolved := checker.SkipAlias(symbol, typeChecker); resolved != nil {
			symbol = resolved
		}
		declaration := symbol.ValueDeclaration
		if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || declaration.Parent == nil || declaration.Parent.Flags&ast.NodeFlagsConst == 0 {
			return false
		}
		value = declaration.Initializer()
	}
	return false
}

// maxConstHops bounds IsFreshObject's walk through consts naming consts.
const maxConstHops = 8
