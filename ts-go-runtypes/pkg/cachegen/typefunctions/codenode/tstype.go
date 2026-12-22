package codenode

import (
	"slices"
	"strconv"
)

// TSType is a TypeScript type as data, immutable and shared freely; nil is no type.
// Every constructor given a nil type returns nil, so a type an untyped walk never names builds nothing around it.
type TSType struct {
	kind TSKind
	// module is TSName's; text is then its id.
	module TypeModule
	number int32
	text   string
	// items print in order, before of.
	items []TSItem
	of    *TSType
	code  *Node
}

// TSItem is a union's arm, a tuple's slot, a generic's argument, or a function's named parameter or an object's member.
type TSItem struct {
	Name     string
	Type     *TSType
	Optional bool
	Rest     bool
}

type TSKind uint8

const (
	// TSName is a type module's export or a run-types type, which the printed module must import.
	TSName TSKind = iota
	// TSWord is a keyword, or a name the module has already: no import comes from it.
	TSWord
	// TSNumber is a number literal, `-1`.
	TSNumber
	// TSPosition is `T[2]`.
	TSPosition
	// TSItems is `T[number]`.
	TSItems
	// TSArray is `T[]`.
	TSArray
	TSUnion
	// TSTuple is `[A, B?, ...C[]]`.
	TSTuple
	// TSParens is `(T)`: the printer adds no parenthesis of its own.
	TSParens
	// TSFunction is `(v: A, w?: B, ...rest: C[]) => R`.
	TSFunction
	// TSConstructor is `new (…) => T` or `abstract new (…) => T`.
	TSConstructor
	// TSPredicate is `v is T`.
	TSPredicate
	// TSGeneric is `Name<A, B>`.
	TSGeneric
	// TSIndexSignature is `{[k: K]: V}`.
	TSIndexSignature
	// TSObject is `{a?: A; b: B}`.
	TSObject
	// TSTemplate is a template literal type; an item's name is the text before its slot.
	TSTemplate
	// TSCode is a type a family still writes as a code node.
	TSCode
	tsKindCount
)

func NameType(name TypeName) *TSType {
	if name.ID == "" {
		return nil
	}
	return &TSType{kind: TSName, module: name.Module, text: name.ID}
}

func WordType(word string) *TSType { return &TSType{kind: TSWord, text: word} }

func NumberType(number int) *TSType { return &TSType{kind: TSNumber, number: int32(number)} }

// CodeType is node as a type; its marks and type names stay its own.
func CodeType(node *Node) *TSType {
	if node == nil {
		return nil
	}
	return &TSType{kind: TSCode, code: node}
}

func around(kind TSKind, text string, of *TSType) *TSType {
	if of == nil {
		return nil
	}
	return &TSType{kind: kind, text: text, of: of}
}

// At is `T[position]`.
func (of *TSType) At(position int) *TSType {
	item := around(TSPosition, "", of)
	if item != nil {
		item.number = int32(position)
	}
	return item
}

// Items is `T[number]`.
func (of *TSType) Items() *TSType { return around(TSItems, "", of) }

func (of *TSType) Array() *TSType { return around(TSArray, "", of) }

func (of *TSType) Parens() *TSType { return around(TSParens, "", of) }

func PredicateType(param string, of *TSType) *TSType { return around(TSPredicate, param, of) }

func composed(kind TSKind, text string, items []TSItem, of *TSType) *TSType {
	if slices.ContainsFunc(items, func(item TSItem) bool { return item.Type == nil }) {
		return nil
	}
	return &TSType{kind: kind, text: text, items: items, of: of}
}

func composedAround(kind TSKind, text string, items []TSItem, of *TSType) *TSType {
	if of == nil {
		return nil
	}
	return composed(kind, text, items, of)
}

func unnamed(types []*TSType) []TSItem {
	items := make([]TSItem, len(types))
	for i, each := range types {
		items[i].Type = each
	}
	return items
}

func UnionType(arms ...*TSType) *TSType { return composed(TSUnion, "", unnamed(arms), nil) }

func TupleType(slots ...TSItem) *TSType { return composed(TSTuple, "", slots, nil) }

func FunctionType(result *TSType, params ...TSItem) *TSType {
	return composedAround(TSFunction, "", params, result)
}

func ConstructorType(instance *TSType, params ...TSItem) *TSType {
	return composedAround(TSConstructor, "new ", params, instance)
}

// AbstractConstructorType also takes a class that cannot be constructed itself.
func AbstractConstructorType(instance *TSType, params ...TSItem) *TSType {
	return composedAround(TSConstructor, "abstract new ", params, instance)
}

func GenericType(name string, arguments ...*TSType) *TSType {
	return composed(TSGeneric, name, unnamed(arguments), nil)
}

func IndexSignatureType(key string, keyType, value *TSType) *TSType {
	return composedAround(TSIndexSignature, "", []TSItem{{Name: key, Type: keyType}}, value)
}

func ObjectType(members ...TSItem) *TSType { return composed(TSObject, "", members, nil) }

// TemplateType is each item's text and slot, then tail.
func TemplateType(tail string, items ...TSItem) *TSType {
	return composed(TSTemplate, tail, items, nil)
}

func sameType(one, other *TSType) bool {
	if one == other {
		return true
	}
	return one != nil && other != nil && one.kind == other.kind && one.module == other.module && one.number == other.number &&
		one.text == other.text && sameType(one.of, other.of) && SameBuild(one.code, other.code) &&
		slices.EqualFunc(one.items, other.items, func(a, b TSItem) bool {
			return a.Name == b.Name && a.Optional == b.Optional && a.Rest == b.Rest && sameType(a.Type, b.Type)
		})
}

// typeVisitor writes a type exactly as built.
func (out *printer) typeVisitor(of *TSType) {
	switch of.kind {
	case TSName:
		out.typeName(TypeName{Module: of.module, ID: of.text})
		return
	case TSWord:
		out.write(of.text)
		return
	case TSNumber:
		out.write(strconv.Itoa(int(of.number)))
		return
	case TSPosition:
		out.typeVisitor(of.of)
		out.write("[")
		out.write(strconv.Itoa(int(of.number)))
		out.write("]")
		return
	case TSItems:
		out.typeVisitor(of.of)
		out.write("[number]")
		return
	case TSArray:
		out.typeVisitor(of.of)
		out.write("[]")
		return
	case TSUnion:
		out.typeItems(of.items, " | ")
		return
	case TSTuple:
		out.write("[")
		out.typeItems(of.items, ", ")
		out.write("]")
		return
	case TSParens:
		out.write("(")
		out.typeVisitor(of.of)
		out.write(")")
		return
	case TSFunction, TSConstructor:
		out.write(of.text)
		out.write("(")
		out.namedTypeItems(of.items, ", ")
		out.write(") => ")
		out.typeVisitor(of.of)
		return
	case TSPredicate:
		out.write(of.text)
		out.write(" is ")
		out.typeVisitor(of.of)
		return
	case TSGeneric:
		out.write(of.text)
		out.write("<")
		out.typeItems(of.items, ", ")
		out.write(">")
		return
	case TSIndexSignature:
		out.write("{[")
		out.namedTypeItems(of.items, "")
		out.write("]: ")
		out.typeVisitor(of.of)
		out.write("}")
		return
	case TSObject:
		out.write("{")
		out.namedTypeItems(of.items, "; ")
		out.write("}")
		return
	case TSTemplate:
		out.write("`")
		for _, item := range of.items {
			out.write(item.Name)
			out.write("${")
			out.typeVisitor(item.Type)
			out.write("}")
		}
		out.write(of.text)
		out.write("`")
		return
	case TSCode:
		out.child(of.code)
		return
	}
	panic("unreachable")
}

func (out *printer) typeItems(items []TSItem, separator string) {
	for i, item := range items {
		if i > 0 {
			out.write(separator)
		}
		if item.Rest {
			out.write("...")
		}
		out.typeVisitor(item.Type)
		if item.Optional {
			out.write("?")
		}
	}
}

func (out *printer) namedTypeItems(items []TSItem, separator string) {
	for i, item := range items {
		if i > 0 {
			out.write(separator)
		}
		if item.Rest {
			out.write("...")
		}
		out.write(item.Name)
		if item.Optional {
			out.write("?")
		}
		out.write(": ")
		out.typeVisitor(item.Type)
	}
}

// typeVisitor records the names a type spells, in print order.
func (names *NameList) typeVisitor(of *TSType) {
	if of == nil {
		return
	}
	switch of.kind {
	case TSName:
		names.Add(TypeName{Module: of.module, ID: of.text})
		return
	case TSWord, TSNumber:
		return
	case TSCode:
		names.nodeVisitor(of.code)
		return
	case TSPosition, TSItems, TSArray, TSUnion, TSTuple, TSParens, TSFunction, TSConstructor, TSPredicate, TSGeneric,
		TSIndexSignature, TSObject, TSTemplate:
		for _, item := range of.items {
			names.typeVisitor(item.Type)
		}
		names.typeVisitor(of.of)
		return
	}
	panic("unreachable")
}

// anyCode asks visit about each code node in the type, in print order, until one says yes.
func (of *TSType) anyCode(visit func(code *Node) bool) bool {
	if of == nil {
		return false
	}
	if of.code != nil {
		return visit(of.code)
	}
	for _, item := range of.items {
		if item.Type.anyCode(visit) {
			return true
		}
	}
	return of.of.anyCode(visit)
}
