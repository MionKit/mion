// Package formatstest is the emit context the format emitter tests share.
package formatstest

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

var ErrorsList = codenode.Argument("er")

type Context struct {
	*formats.CodeContext
	// Items holds each hoisted line under its name.
	Items map[string]string
}

func NewContext() *Context {
	return &Context{CodeContext: formats.NewCodeContext(), Items: map[string]string{}}
}

// UsePureFn spells the readable name: the real alias is a hash.
func (ctx *Context) UsePureFn(id string) *codenode.Node {
	ctx.PureFns = append(ctx.PureFns, id)
	return codenode.Text(purefnids.NameOf(id))
}

func (ctx *Context) Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node {
	name := ctx.CodeContext.Hoist(prefix, key, build)
	if name != nil {
		if _, known := ctx.Items[name.Src()]; !known {
			ctx.Items[name.Src()] = ctx.Lines[len(ctx.Lines)-1]
		}
	}
	return name
}
