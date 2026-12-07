package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// ParseEmitter emits fused wire decode + validate bodies (Phase 0 stub: only root any/unknown).
type ParseEmitter struct{}

func (ParseEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports lets unsupported kinds reach Emit's CodeNS so they compile to alwaysThrow.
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
