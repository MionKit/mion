package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// parseStrategy selects how ParseEmitter handles decoded containers (clone is the Phase 0-5 default).
type parseStrategy int

const (
	parseStrategyClone parseStrategy = iota
)

// parseUnknownsMode selects how ParseEmitter handles undeclared object keys.
type parseUnknownsMode int

const (
	parseUnknownsDefault parseUnknownsMode = iota
	parseUnknownsStrict
	parseUnknownsUnionKeys
)

// ParseEmitter emits fused wire decoding + validation bodies for the `parse` family.
// Phase 0 stub: only root `any` / `unknown` pass through as identity noops; all other kinds emit CodeNS.
type ParseEmitter struct {
	strategy parseStrategy
	unknowns parseUnknownsMode
}

func (ParseEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports admits every non-nil RunType so unsupported kinds flow through Emit as CodeNS and compile to alwaysThrow.
func (ParseEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

func (ParseEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

func (ParseEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForParse(rt, ctx)
}

func (ParseEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

func (ParseEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (ParseEmitter) ReturnName() string { return "v" }

// Emit returns an identity noop for `any` / `unknown` and CodeNS for every other kind in Phase 0.
func (ParseEmitter) Emit(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeS}
	default:
		return RTCode{Code: "", Type: CodeNS}
	}
}
