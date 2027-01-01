package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/jsnum"
)

// EnumMember is one member of an enum. Value is a string or a jsnum.Number, nil when only the running program knows it.
type EnumMember struct {
	Name        string
	Value       any
	Declaration *ast.Node
}

// IsRefused reports a member no generated function can check: `===` never matches NaN.
func (member EnumMember) IsRefused() bool {
	number, isNumber := member.Value.(jsnum.Number)
	return member.Value == nil || isNumber && number.IsNaN()
}

// EnumMembers lists the members of an enum type in declaration order, or the one member tsType is.
func EnumMembers(typeChecker *checker.Checker, tsType *checker.Type) []EnumMember {
	symbol := tsType.Symbol()
	if symbol == nil {
		return nil
	}
	if isMember(symbol) {
		siblings := symbol.ValueDeclaration.Parent.Members()
		return []EnumMember{declaredMember(typeChecker, siblings, slices.Index(siblings, symbol.ValueDeclaration))}
	}
	var members []EnumMember
	for _, declaration := range symbol.Declarations {
		// A namespace merged with the enum declares no members.
		if declaration.Kind == ast.KindEnumDeclaration {
			siblings := declaration.Members()
			for index := range siblings {
				members = append(members, declaredMember(typeChecker, siblings, index))
			}
		}
	}
	return members
}

// declaredMember reads one member of an `enum` block. Siblings are its own block's: TypeScript restarts at 0 in each.
func declaredMember(typeChecker *checker.Checker, siblings []*ast.Node, index int) EnumMember {
	node := siblings[index]
	member := EnumMember{Name: node.Symbol().Name, Value: typeChecker.GetConstantValue(node), Declaration: node}
	// `tsc` writes every value it knows into a `.d.ts`, so a member written without one is counted as TypeScript counts.
	if member.Value != nil || node.Initializer() != nil || node.Parent.Flags&ast.NodeFlagsAmbient == 0 || ast.IsEnumConst(node.Parent) {
		return member
	}
	last := index
	for last >= 0 && siblings[last].Initializer() == nil {
		last--
	}
	if last < 0 {
		member.Value = jsnum.Number(index)
	} else if number, isNumber := typeChecker.GetConstantValue(siblings[last]).(jsnum.Number); isNumber && !number.IsNaN() {
		member.Value = number + jsnum.Number(index-last)
	}
	return member
}

// countedMember reads `Level.Low` of `declare enum Level {Low, High}` as `0`, the value its own function checks.
func countedMember(typeChecker *checker.Checker, tsType *checker.Type) *checker.Type {
	members := EnumMembers(typeChecker, tsType)
	if len(members) != 1 || !isMember(tsType.Symbol()) || members[0].IsRefused() {
		return tsType
	}
	return checkerNumberLiteralType(typeChecker, members[0].Value.(jsnum.Number))
}

func isMember(symbol *ast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration != nil && symbol.ValueDeclaration.Kind == ast.KindEnumMember
}

// IsValuelessMember reports an enum member used as a type that has no value to check. Call it on a Readable type.
func IsValuelessMember(tsType *checker.Type) bool {
	flags := tsType.Flags()
	if flags&checker.TypeFlagsNumberLiteral != 0 {
		// Only an enum member can be a literal NaN.
		number, isNumber := tsType.AsLiteralType().Value().(jsnum.Number)
		return isNumber && number.IsNaN()
	}
	return flags&checker.TypeFlagsEnum != 0
}

// EnumName is the name of the enum a member is declared in.
func EnumName(member *ast.Node) string { return member.Parent.Symbol().Name }
