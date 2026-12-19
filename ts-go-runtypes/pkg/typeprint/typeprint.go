// Package typeprint prints a RunType graph as TypeScript type text: each output form is one Printer whose
// PrintVisitor is one switch over every kind, and Print is the front door they all share.
package typeprint

import (
	"fmt"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// Printer spells one output form: the hooks Print consults, then its PrintVisitor for the kind.
type Printer interface {
	// Reference answers a node that prints as a name, placeholder or self reference instead of its structure.
	Reference(w *Walk, n *reflection.RunType) (text string, isRef bool, err error)
	// BackEdge answers a node already on the walk path that Reference did not close.
	BackEdge(w *Walk, n *reflection.RunType) (string, error)
	// Format answers a node carrying a format brand the output spells instead of its kind.
	Format(w *Walk, n *reflection.RunType) (text string, isFormat bool, err error)
	// Meta wraps a node's printed text with its user-metadata intersection.
	Meta(w *Walk, n *reflection.RunType, base string) (string, error)

	// PrintVisitor spells n's kind: one switch over every kind.
	PrintVisitor(w *Walk, n *reflection.RunType) (string, error)
}

// Refusal is a node the output has no spelling for.
type Refusal struct{ Message string }

func (refusal *Refusal) Error() string { return refusal.Message }

func refuse(format string, args ...any) error {
	return &Refusal{Message: fmt.Sprintf(format, args...)}
}

// Unsupported refuses a kind outside an output's coverage.
func Unsupported(n *reflection.RunType) error {
	return refuse("%s is not convertible yet (see https://mion.io/runtypes/devtools/source-conversion)", schemadoc.KindLabel(n.Kind))
}

// Walk is one print's state: the graph, the printer and the path guarding cycles.
type Walk struct {
	printer Printer
	Resolve func(id string) *reflection.RunType
	// RootID is the printed root's id, where self references close.
	RootID string
	// InnerCycle records a back-edge reached on the path, a cycle closing below the root.
	InnerCycle bool
	path       map[string]bool
	container  *reflection.RunType
	memberAt   int
	modules    []string
	named      map[string]bool
}

// NewWalk starts a walk over resolve for printer.
func NewWalk(printer Printer, resolve func(id string) *reflection.RunType, rootID string) *Walk {
	return &Walk{printer: printer, Resolve: resolve, RootID: rootID}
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

// Modules lists the ids of the modules the printed text names, in order of first use.
func (w *Walk) Modules() []string { return w.modules }

func (w *Walk) nameModule(id string) {
	if w.named == nil {
		w.named = map[string]bool{}
	}
	if !w.named[id] {
		w.named[id] = true
		w.modules = append(w.modules, id)
	}
}

// Container is the node whose member the walk is printing, and MemberIndex that member's position in it.
func (w *Walk) Container() *reflection.RunType { return w.container }

func (w *Walk) MemberIndex() int { return w.memberAt }

// Print renders n: its reference, else its structure through the printer, wrapped in its metadata.
func Print(w *Walk, n *reflection.RunType) (string, error) {
	n = w.Deref(n)
	if n == nil {
		return "", Unsupported(&reflection.RunType{Kind: reflection.KindRef})
	}
	// A type is never its container's member, so a member kind reached here refuses.
	defer w.inMember(nil, 0)()
	if text, isRef, err := w.printer.Reference(w, n); isRef || err != nil {
		return text, err
	}
	leave, entered := w.Enter(n)
	if !entered {
		return w.printer.BackEdge(w, n)
	}
	defer leave()
	text, err := printCore(w, n)
	if err != nil {
		return "", err
	}
	return w.printer.Meta(w, n, text)
}

// printCore renders n's format or kind spelling, without reference, cycle guard or metadata.
func printCore(w *Walk, n *reflection.RunType) (string, error) {
	if text, isFormat, err := w.printer.Format(w, n); isFormat || err != nil {
		return text, err
	}
	return dispatch(w, n)
}

// dispatch hands n to the printer's visitor; an unresolved ref has no kind to print.
func dispatch(w *Walk, n *reflection.RunType) (string, error) {
	if n.Kind < 0 || n.Kind >= reflection.NumKinds {
		return "", Unsupported(n)
	}
	return w.printer.PrintVisitor(w, n)
}

// PrintMember dispatches member, the index-th member of container, with Container and MemberIndex naming them.
func PrintMember(w *Walk, container *reflection.RunType, index int, member *reflection.RunType) (string, error) {
	defer w.inMember(container, index)()
	return dispatch(w, member)
}

// inMember names the container and member index until the returned restore runs.
func (w *Walk) inMember(container *reflection.RunType, index int) (restore func()) {
	outerContainer, outerIndex := w.container, w.memberAt
	w.container, w.memberAt = container, index
	return func() { w.container, w.memberAt = outerContainer, outerIndex }
}

// AnonymousCycle refuses a cycle through no named type: only a name closes one.
func AnonymousCycle() error {
	return refuse("cycle through an unnamed type has no conversion spelling (name the cycling type and convert it too)")
}
