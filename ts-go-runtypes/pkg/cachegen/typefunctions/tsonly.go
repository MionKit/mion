package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

// Shared by every body: a type is immutable.
var (
	typeAny           = codenode.WordType("any")
	typeAnyList       = typeAny.Array()
	typeUnknown       = codenode.WordType("unknown")
	typeUnknownList   = typeUnknown.Array()
	typeNever         = codenode.WordType("never")
	typeUndefined     = codenode.WordType("undefined")
	typeVoid          = codenode.WordType("void")
	typeNull          = codenode.WordType("null")
	typeString        = codenode.WordType("string")
	typeNumber        = codenode.WordType("number")
	typeBoolean       = codenode.WordType("boolean")
	typeRTUtils       = codenode.NameType(codenode.RTUtils)
	typePureFnId      = codenode.NameType(codenode.PureFnId)
	typeObjectOrNull  = codenode.UnionType(codenode.WordType("object"), typeNull)
	typeUnknownRecord = codenode.GenericType("Record", typeString, typeUnknown)
	// A union's `[-1, value]` for an object member.
	typeObjectPair = codenode.TupleType(codenode.TSItem{Type: codenode.NumberType(-1)}, codenode.TSItem{Type: typeUnknown})
	// Extract's filter for a union wire's object member pair.
	typeObjectWirePair = codenode.TupleType(codenode.TSItem{Type: codenode.NumberType(-1)}, codenode.TSItem{Type: codenode.WordType("object")})
	typeScalar         = codenode.UnionType(typeString, typeNumber, typeBoolean, typeNull)
	typeNumberKey      = codenode.WordType("`${number}`")
)

// tsOnly says the output is typed. In untyped output each method gives back what it was handed, or no type.
type tsOnly bool

func (w *Walker) ts() tsOnly { return w != nil && tsOnly(w.Typed) }

// only: every codenode constructor takes a nil type as nothing to write.
func (ts tsOnly) only(of *codenode.TSType) *codenode.TSType {
	if !ts {
		return nil
	}
	return of
}

// name is nil for a type with no id too.
func (ts tsOnly) name(name codenode.TypeName) *codenode.TSType {
	if !ts {
		return nil
	}
	return codenode.NameType(name)
}

func (ts tsOnly) nonNull(child *codenode.Node) *codenode.Node {
	if !ts {
		return child
	}
	return codenode.NonNull(child)
}
