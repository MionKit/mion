// Package typeprint prints a reflection RunType graph as TypeScript type text. Each output form (the `mion convert`
// type target, api-types declarations, the `T_<id>` data modules, the `W_<id>` wire modules) is one Generator with a
// method per kind; Print is the one walk every output shares.
package typeprint

import (
	"fmt"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// Generator spells one output form. A generator missing a kind method does not compile.
type Generator interface {
	// Reference answers a node that prints as a name, placeholder or self reference instead of its structure.
	Reference(w *Walk, n *reflection.RunType) (text string, isRef bool, err error)
	// BackEdge answers a node already on the walk path that Reference did not close.
	BackEdge(w *Walk, n *reflection.RunType) (string, error)
	// Format answers a node carrying a format brand the output spells instead of its kind.
	Format(w *Walk, n *reflection.RunType) (text string, isFormat bool, err error)
	// Meta wraps a node's printed text with its user-metadata intersection.
	Meta(w *Walk, n *reflection.RunType, base string) (string, error)

	Never(w *Walk, n *reflection.RunType) (string, error)
	Any(w *Walk, n *reflection.RunType) (string, error)
	Unknown(w *Walk, n *reflection.RunType) (string, error)
	Void(w *Walk, n *reflection.RunType) (string, error)
	Object(w *Walk, n *reflection.RunType) (string, error)
	String(w *Walk, n *reflection.RunType) (string, error)
	Number(w *Walk, n *reflection.RunType) (string, error)
	Boolean(w *Walk, n *reflection.RunType) (string, error)
	Symbol(w *Walk, n *reflection.RunType) (string, error)
	BigInt(w *Walk, n *reflection.RunType) (string, error)
	Null(w *Walk, n *reflection.RunType) (string, error)
	Undefined(w *Walk, n *reflection.RunType) (string, error)
	Regexp(w *Walk, n *reflection.RunType) (string, error)
	Literal(w *Walk, n *reflection.RunType) (string, error)
	TemplateLiteral(w *Walk, n *reflection.RunType) (string, error)
	Property(w *Walk, n *reflection.RunType) (string, error)
	Method(w *Walk, n *reflection.RunType) (string, error)
	Function(w *Walk, n *reflection.RunType) (string, error)
	Parameter(w *Walk, n *reflection.RunType) (string, error)
	Promise(w *Walk, n *reflection.RunType) (string, error)
	Class(w *Walk, n *reflection.RunType) (string, error)
	Enum(w *Walk, n *reflection.RunType) (string, error)
	Union(w *Walk, n *reflection.RunType) (string, error)
	Array(w *Walk, n *reflection.RunType) (string, error)
	Tuple(w *Walk, n *reflection.RunType) (string, error)
	TupleMember(w *Walk, n *reflection.RunType) (string, error)
	ObjectLiteral(w *Walk, n *reflection.RunType) (string, error)
	IndexSignature(w *Walk, n *reflection.RunType) (string, error)
	PropertySignature(w *Walk, n *reflection.RunType) (string, error)
	MethodSignature(w *Walk, n *reflection.RunType) (string, error)
	CallSignature(w *Walk, n *reflection.RunType) (string, error)
}

type arm func(Generator, *Walk, *reflection.RunType) (string, error)

// arms is the dispatch table, one entry per kind. Kinds the serializer never hands a printer refuse.
var arms = [...]arm{
	reflection.KindNever:             Generator.Never,
	reflection.KindAny:               Generator.Any,
	reflection.KindUnknown:           Generator.Unknown,
	reflection.KindVoid:              Generator.Void,
	reflection.KindObject:            Generator.Object,
	reflection.KindString:            Generator.String,
	reflection.KindNumber:            Generator.Number,
	reflection.KindBoolean:           Generator.Boolean,
	reflection.KindSymbol:            Generator.Symbol,
	reflection.KindBigInt:            Generator.BigInt,
	reflection.KindNull:              Generator.Null,
	reflection.KindUndefined:         Generator.Undefined,
	reflection.KindRegexp:            Generator.Regexp,
	reflection.KindLiteral:           Generator.Literal,
	reflection.KindTemplateLiteral:   Generator.TemplateLiteral,
	reflection.KindProperty:          Generator.Property,
	reflection.KindMethod:            Generator.Method,
	reflection.KindFunction:          Generator.Function,
	reflection.KindParameter:         Generator.Parameter,
	reflection.KindPromise:           Generator.Promise,
	reflection.KindClass:             Generator.Class,
	reflection.KindTypeParameter:     refuseKind,
	reflection.KindEnum:              Generator.Enum,
	reflection.KindUnion:             Generator.Union,
	reflection.KindIntersection:      refuseKind,
	reflection.KindArray:             Generator.Array,
	reflection.KindTuple:             Generator.Tuple,
	reflection.KindTupleMember:       Generator.TupleMember,
	reflection.KindEnumMember:        refuseKind,
	reflection.KindRest:              refuseKind,
	reflection.KindObjectLiteral:     Generator.ObjectLiteral,
	reflection.KindIndexSignature:    Generator.IndexSignature,
	reflection.KindPropertySignature: Generator.PropertySignature,
	reflection.KindMethodSignature:   Generator.MethodSignature,
	reflection.KindInfer:             refuseKind,
	reflection.KindCallSignature:     Generator.CallSignature,
}

// A kind added to reflection without a table entry, or an entry past the last kind, fails to build.
var (
	_ [len(arms) - int(reflection.NumKinds)]struct{}
	_ [int(reflection.NumKinds) - len(arms)]struct{}
)

// refuseKind answers the kinds the serializer collapses: an intersection, an enum member reference, a rest element,
// a type parameter, an infer.
func refuseKind(_ Generator, _ *Walk, n *reflection.RunType) (string, error) {
	return "", Unsupported(n)
}

// Refusal is a node the output has no spelling for.
type Refusal struct{ Message string }

func (refusal *Refusal) Error() string { return refusal.Message }

// Refuse builds a refusal with a formatted message.
func Refuse(format string, args ...any) error {
	return &Refusal{Message: fmt.Sprintf(format, args...)}
}

// Unsupported refuses a kind outside an output's coverage.
func Unsupported(n *reflection.RunType) error {
	return Refuse("%s is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", schemadoc.KindLabel(n.Kind))
}

// Walk is one print's state: the graph, the generator and the path guarding cycles.
type Walk struct {
	Gen     Generator
	Resolve func(id string) *reflection.RunType
	// RootID is the printed root's id, where self references close.
	RootID string
	// InnerCycle records a back-edge reached on the path, a cycle closing below the root.
	InnerCycle bool
	path       map[string]bool
	container  *reflection.RunType
	memberAt   int
}

// NewWalk starts a walk over resolve for gen.
func NewWalk(gen Generator, resolve func(id string) *reflection.RunType, rootID string) *Walk {
	return &Walk{Gen: gen, Resolve: resolve, RootID: rootID}
}

// Deref follows a `{kind:-1, id}` ref sentinel to its canonical node.
func (w *Walk) Deref(n *reflection.RunType) *reflection.RunType {
	if n != nil && n.Kind == reflection.KindRef && w.Resolve != nil {
		return w.Resolve(n.ID)
	}
	return n
}

// Depth is the number of nodes on the path; zero at the root.
func (w *Walk) Depth() int { return len(w.path) }

// Enter marks n as on-path and returns the unmark func; false when n already was, a back-edge.
func (w *Walk) Enter(n *reflection.RunType) (func(), bool) {
	if n == nil || n.ID == "" {
		return func() {}, true
	}
	if w.path == nil {
		w.path = map[string]bool{}
	}
	if w.path[n.ID] {
		w.InnerCycle = true
		return nil, false
	}
	w.path[n.ID] = true
	return func() { delete(w.path, n.ID) }, true
}

// Container is the node whose member the walk is printing, and MemberIndex that member's position in it.
func (w *Walk) Container() *reflection.RunType { return w.container }

func (w *Walk) MemberIndex() int { return w.memberAt }

// Print renders n: its reference, else its structure through the generator, wrapped in its metadata.
func Print(w *Walk, n *reflection.RunType) (string, error) {
	n = w.Deref(n)
	if n == nil {
		return "", Unsupported(&reflection.RunType{Kind: reflection.KindRef})
	}
	// A type is never its container's member, so a member kind reached here refuses as before.
	defer w.inMember(nil, 0)()
	if text, isRef, err := w.Gen.Reference(w, n); isRef || err != nil {
		return text, err
	}
	leave, entered := w.Enter(n)
	if !entered {
		return w.Gen.BackEdge(w, n)
	}
	defer leave()
	text, err := printCore(w, n)
	if err != nil {
		return "", err
	}
	return w.Gen.Meta(w, n, text)
}

// printCore renders n's format or kind spelling, without reference, cycle guard or metadata.
func printCore(w *Walk, n *reflection.RunType) (string, error) {
	if text, isFormat, err := w.Gen.Format(w, n); isFormat || err != nil {
		return text, err
	}
	return Dispatch(w, n)
}

// Dispatch calls the generator's method for n's kind.
func Dispatch(w *Walk, n *reflection.RunType) (string, error) {
	if n.Kind < 0 || int(n.Kind) >= len(arms) {
		return "", Unsupported(n)
	}
	return arms[n.Kind](w.Gen, w, n)
}

// PrintMember dispatches member, the index-th member of container, with Container and MemberIndex naming them.
func PrintMember(w *Walk, container *reflection.RunType, index int, member *reflection.RunType) (string, error) {
	defer w.inMember(container, index)()
	return Dispatch(w, member)
}

// inMember names the container and member index until the returned restore runs.
func (w *Walk) inMember(container *reflection.RunType, index int) (restore func()) {
	outerContainer, outerIndex := w.container, w.memberAt
	w.container, w.memberAt = container, index
	return func() { w.container, w.memberAt = outerContainer, outerIndex }
}

// AnonymousCycle refuses a cycle through no named type: only a name closes one.
func AnonymousCycle() error {
	return Refuse("cycle through an unnamed type has no conversion spelling (name the cycling type and convert it too)")
}
