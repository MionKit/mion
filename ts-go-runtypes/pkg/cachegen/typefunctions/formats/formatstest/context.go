// Package formatstest is the emit context the format emitter tests share.
package formatstest

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

// ErrorsList is the errors function's list argument.
var ErrorsList = codenode.Argument("er")

// Context records what an emitter hoists and which pure fns it reaches.
type Context struct {
	*formats.ScratchEmitContext
	// Items holds each hoisted line under its name, Lines in order.
	Items   map[string]string
	Lines   []string
	PureFns []string
	shared  map[string]string
}

func NewContext() *Context {
	return &Context{ScratchEmitContext: formats.NewScratchEmitContext(), Items: map[string]string{}, shared: map[string]string{}}
}

// UsePureFn spells the pure fn's readable name: the real alias comes from the id, a hash.
func (ctx *Context) UsePureFn(id string) *codenode.Node {
	ctx.PureFns = append(ctx.PureFns, id)
	return codenode.Text(purefnids.NameOf(id))
}

func (ctx *Context) Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node {
	if name, known := ctx.shared[prefix+key]; known {
		return codenode.Text(name)
	}
	value := build()
	if value == nil {
		return nil
	}
	name := ctx.NextLocalVar(prefix)
	line := "const " + name + "=" + value.Src()
	ctx.Items[name], ctx.Lines = line, append(ctx.Lines, line)
	if key != "" {
		ctx.shared[prefix+key] = name
	}
	return codenode.Text(name)
}

// Prologue joins every hoisted line in order.
func (ctx *Context) Prologue() string { return strings.Join(ctx.Lines, ";") }
