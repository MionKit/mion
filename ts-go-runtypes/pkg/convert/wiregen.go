package convert

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

var _ typeprint.Generator = (*cloneWireGen)(nil)

func (g *cloneWireGen) Format(_ *typeprint.Walk, n *reflection.RunType) (string, bool, error) {
	return "", false, nil
}

func (g *cloneWireGen) Never(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "never", nil
}

func (g *cloneWireGen) Any(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "any", nil
}

func (g *cloneWireGen) Unknown(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "unknown", nil
}

func (g *cloneWireGen) Void(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *cloneWireGen) Object(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "object", nil
}

func (g *cloneWireGen) String(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *cloneWireGen) Number(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "number", nil
}

func (g *cloneWireGen) Boolean(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "boolean", nil
}

func (g *cloneWireGen) Symbol(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

func (g *cloneWireGen) BigInt(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "string", nil
}

func (g *cloneWireGen) Null(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "null", nil
}

func (g *cloneWireGen) Undefined(_ *typeprint.Walk, _ *reflection.RunType) (string, error) {
	return "undefined", nil
}

func (g *cloneWireGen) Regexp(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return g.nonData(n)
}

func (g *cloneWireGen) Literal(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	if typeprint.HasFlag(n, "symbol") {
		return g.nonData(n)
	}
	if typeprint.HasFlag(n, "bigint") {
		digits, ok := n.Literal.(string)
		if !ok {
			return "", typeprint.Unsupported(n)
		}
		return quoteSingle(strings.TrimSuffix(digits, "n")), nil
	}
	return typeprint.LiteralText(n)
}

func (g *cloneWireGen) TemplateLiteral(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.TemplateLiteral(n)
}

func (g *cloneWireGen) Enum(_ *typeprint.Walk, n *reflection.RunType) (string, error) {
	return typeprint.EnumValues(n)
}

// nonData answers a node no JSON encoder can write: the encoder always throws, so `null` holds no value under scriptc,
// which has no array form for `never`; elsewhere it refuses.
func (g *cloneWireGen) nonData(n *reflection.RunType) (string, error) {
	if g.ctx.flags&flagsWireNonDataNull != 0 {
		return "null", nil
	}
	return "", typeprint.Unsupported(n)
}
