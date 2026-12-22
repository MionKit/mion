package codenode

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// TypeModule is the kind of module a type name comes from.
type TypeModule uint8

const (
	// ValueType is `T_<id>`, the type itself.
	ValueType TypeModule = iota
	// WireType is `W_<id>`, its JSON wire.
	WireType
	// CompactType is `C_<id>`, its compact JSON wire.
	CompactType
	// ClassData is `D_<id>`, a registered class's data.
	ClassData
	// ClassHandler is `__rtcs_<id>`, a registered class's typed handler: a value, so untyped code spells it too.
	ClassHandler
	typeModuleCount
)

func (module TypeModule) Prefix() string {
	switch module {
	case ValueType:
		return constants.TypeRefPrefix
	case WireType:
		return constants.WireTypeRefPrefix
	case CompactType:
		return constants.CompactTypeRefPrefix
	case ClassData:
		return constants.ClassDataRefPrefix
	case ClassHandler:
		return constants.ClassHandlerRefPrefix
	}
	panic("unreachable")
}

// ModuleOf is the module whose exports start with prefix.
func ModuleOf(prefix string) (TypeModule, bool) {
	for module := range typeModuleCount {
		if module.Prefix() == prefix {
			return module, true
		}
	}
	return 0, false
}

// TypeName is a type module's export: its module and the runtype id; no id is no name.
type TypeName struct {
	Module TypeModule
	ID     string
}

// Named is a leaf spelling name, nil for no name.
func Named(name TypeName) *Node {
	if name.ID == "" {
		return nil
	}
	return &Node{kind: KindTypeName, text: name.Module.Prefix() + name.ID, module: name.Module}
}

func (node *Node) typeName() TypeName {
	return TypeName{Module: node.module, ID: node.text[len(node.module.Prefix()):]}
}

// TypeNames lists each type name root's code spells, once, in print order.
func TypeNames(root *Node) []TypeName {
	var names typeNames
	if root != nil {
		names.nodeVisitor(root)
	}
	return names.found
}

type typeNames struct {
	found []TypeName
}

func (names *typeNames) nodeVisitor(node *Node) {
	switch node.kind {
	case KindText, KindReference, KindPath:
		return
	case KindTypeName:
		if name := node.typeName(); !slices.Contains(names.found, name) {
			names.found = append(names.found, name)
		}
		return
	case KindAccessor:
		names.stepVisitor(node.accessor)
		return
	case KindGlue:
		for _, piece := range node.glue.pieces {
			names.nodeVisitor(piece.child)
		}
		return
	case KindDeclaration:
		names.nodeVisitor(node.rare.declaration.value[0])
		return
	}
	panic("unreachable")
}

// stepVisitor follows the steps the accessor spells: a local is its name alone, never what it was taken from.
func (names *typeNames) stepVisitor(accessor *Accessor) {
	switch accessor.step {
	case StepArgument, StepCounter, StepKey, StepElement:
		return
	case StepMember, StepPosition, StepFromEnd, StepUnwrap, StepReplaced, StepNonNull:
		names.stepVisitor(accessor.base)
		return
	case StepView:
		names.stepVisitor(accessor.base)
		if accessor.cast != nil {
			names.nodeVisitor(accessor.cast)
		}
		return
	case StepIndex:
		names.stepVisitor(accessor.base)
		names.stepVisitor(accessor.index)
		return
	}
	panic("unreachable")
}
