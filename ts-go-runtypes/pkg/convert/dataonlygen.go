package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*dataOnlyGen)(nil)

func (g *dataOnlyGen) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return g.ctx.formatBrand(n)
}

func (g *dataOnlyGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *dataOnlyGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *dataOnlyGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *dataOnlyGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "void", nil
}

func (g *dataOnlyGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *dataOnlyGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *dataOnlyGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *dataOnlyGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *dataOnlyGen) Symbol(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "symbol", nil
}

func (g *dataOnlyGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "bigint", nil
}

func (g *dataOnlyGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *dataOnlyGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *dataOnlyGen) Regexp(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "RegExp", nil
}

func (g *dataOnlyGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.LiteralText(n)
}

func (g *dataOnlyGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *dataOnlyGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

func (g *dataOnlyGen) Array(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.typedArrayText(n)
}

func (g *dataOnlyGen) Promise(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.ctx.promiseText(n)
}

func (g *dataOnlyGen) Class(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.IsUserClass(n) {
		return g.ctx.classDataText(n)
	}
	if text, ok, err := g.ctx.nativeClassText(n); ok {
		return text, err
	}
	return withErr(g.ctx.classSpelling(n))
}
