package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

// Types every body may name, shared: a type is immutable and holds no node.
var (
	typeAny       = codenode.WordType("any")
	typeUnknown   = codenode.WordType("unknown")
	typeNever     = codenode.WordType("never")
	typeUndefined = codenode.WordType("undefined")
	typeNull      = codenode.WordType("null")
	typeString    = codenode.WordType("string")
	typeNumber    = codenode.WordType("number")
	typeBoolean   = codenode.WordType("boolean")
	typeRTUtils   = codenode.NameType(codenode.RTUtils)
	typePureFnId  = codenode.NameType(codenode.PureFnId)
)

// tsOnly says the output is typed. In untyped output each method gives back what it was handed, so no type is built.
type tsOnly bool

func (w *Walker) ts() tsOnly { return w != nil && tsOnly(w.Typed) }

// only is of, nil in untyped output; every codenode constructor takes a nil type as nothing to write.
func (ts tsOnly) only(of *codenode.TSType) *codenode.TSType {
	if !ts {
		return nil
	}
	return of
}

func (ts tsOnly) cast(child *codenode.Node, of *codenode.TSType, form codenode.CastForm) *codenode.Node {
	return codenode.Cast(child, ts.only(of), form)
}

func (ts tsOnly) nonNull(child *codenode.Node) *codenode.Node {
	if !ts {
		return child
	}
	return codenode.NonNull(child)
}

// wordArgument is `<word>` after a callee; word is a name the module has already.
func (ts tsOnly) wordArgument(word string) *codenode.Node {
	if !ts {
		return nil
	}
	return codenode.TypeArguments(codenode.WordType(word))
}
