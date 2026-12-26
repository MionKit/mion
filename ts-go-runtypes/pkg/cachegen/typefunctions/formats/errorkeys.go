package formats

import (
	"sort"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
)

// ScratchEmitContext discards a throwaway emit's code, hoists and diagnostics; embed it to keep the diagnostics.
type ScratchEmitContext struct {
	counters map[string]int
}

// NewScratchEmitContext returns an empty ScratchEmitContext.
func NewScratchEmitContext() *ScratchEmitContext {
	return &ScratchEmitContext{counters: map[string]int{}}
}

func (*ScratchEmitContext) AddPureFnDependency(string)         {}
func (*ScratchEmitContext) UsePureFn(id string) *codenode.Node { return codenode.Text("pf_" + id) }
func (*ScratchEmitContext) EmitDiagnostic(string, ...string)   {}
func (*ScratchEmitContext) JSEngine() jsengine.Engine          { return nil }
func (*ScratchEmitContext) PatternSampleCount() int            { return 0 }
func (*ScratchEmitContext) PatternGenFailure(_, _ string) PatternGenFailure {
	return PatternGenFailure{}
}

func (ctx *ScratchEmitContext) Hoist(prefix, _ string, build func() *codenode.Node) *codenode.Node {
	if build() == nil {
		return nil
	}
	return codenode.Text(ctx.NextLocalVar(prefix))
}

func (*ScratchEmitContext) EmitsTypes() bool { return false }

func (ctx *ScratchEmitContext) NextLocalVar(prefix string) string {
	name := prefix + strconv.Itoa(ctx.counters[prefix])
	ctx.counters[prefix]++
	return name
}

// ErrorKeyList is the sorted, deduped shape Emitter.ErrorKeys returns.
func ErrorKeyList(keys ...string) []string {
	seen := map[string]bool{}
	for _, key := range keys {
		seen[key] = true
	}
	return sortedKeys(seen)
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// HasErrorKeySamples reports whether errorKeySamples covers the format.
func HasErrorKeySamples(name string) bool {
	return len(errorKeySamples[name]) > 0
}

// SampledParams returns the params a format's samples set, plus the ones excluded on purpose.
func SampledParams(name string) []string {
	seen := map[string]bool{}
	for _, params := range errorKeySamples[name] {
		for key := range params {
			seen[key] = true
		}
	}
	for key := range excludedParams[name] {
		seen[key] = true
	}
	return sortedKeys(seen)
}

// ExcludedParams returns a format's deliberately unsampled params, keyed to the reason.
func ExcludedParams(name string) map[string]string {
	return excludedParams[name]
}

// SampledFormatNames returns every format name errorKeySamples or excludedParams mentions.
func SampledFormatNames() []string {
	seen := map[string]bool{}
	for name := range errorKeySamples {
		seen[name] = true
	}
	for name := range excludedParams {
		seen[name] = true
	}
	return sortedKeys(seen)
}
