package resolver

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/diskcache"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/textpos"
)

// mockRelevantFormatCodes make a mock throw or come out invalid; a mock-only site has no validator to raise them.
var mockRelevantFormatCodes = map[string]bool{
	diagnostics.CodeFMTInvalidParams:    true,
	diagnostics.CodeFMTSampleBounds:     true,
	diagnostics.CodeFMTSampleMismatch:   true,
	diagnostics.CodeFMTSampleGenFailed:  true,
	diagnostics.CodeFMTPatternTimeout:   true,
	diagnostics.CodeFMTMissingJsRuntime: true,
	diagnostics.CodeFMTGeneratorInvalid: true,
}

// mockSiteFormatDiagnostics must run after enrichPatternSamples, so a generated sample pool counts.
// No family walker covers a mock-only site, and the mock walks the whole graph, so every reachable format is checked.
func (sess *Session) mockSiteFormatDiagnostics(sites []protocol.Site) []diagnostics.Diagnostic {
	if sess == nil || sess.cache == nil {
		return nil
	}
	refTable := sess.cache.NodesView()
	var out []diagnostics.Diagnostic
	for _, site := range sites {
		root := refTable[site.ID]
		if !isMockOnlySite(site) || root == nil {
			continue
		}
		recorder := &formatProblemRecorder{ScratchEmitContext: formats.NewScratchEmitContext(), sess: sess, refTable: refTable, seen: map[string]bool{}}
		reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
			recorder.check(node)
			return reflection.WalkContinue
		})
		if len(recorder.findings) == 0 {
			continue
		}
		diagSite := diagnostics.Site{FilePath: site.File}
		if sourceFile, err := sess.sourceFile(site.File); err == nil && sourceFile != nil {
			diagSite.StartLine, diagSite.StartCol = textpos.LineCol(sourceFile, site.Pos)
		}
		for _, finding := range recorder.findings {
			out = append(out, diagnostics.New(finding.Code, diagSite, finding.Args...))
		}
	}
	return out
}

// isMockOnlySite is a site demanding only scan.go's mockFormatTransformDemand: no validator is compiled for it.
func isMockOnlySite(site protocol.Site) bool {
	if site.ID == "" || site.FnId != "" || len(site.FnIds) != 0 || len(site.Demand) != 1 {
		return false
	}
	return site.Demand[0].FamilyTag == mockFormatTransformDemand()[0].FamilyTag
}

// formatProblemRecorder keeps only diagnostics: the scratch context discards emitted code and hoisted declarations.
type formatProblemRecorder struct {
	*formats.ScratchEmitContext
	sess     *Session
	refTable map[string]*reflection.RunType
	findings []diskcache.CachedDiagnostic
	seen     map[string]bool
}

func (recorder *formatProblemRecorder) check(node *reflection.RunType) {
	for _, message := range typefunctions.InvalidParams(node, func(ref *reflection.RunType) *reflection.RunType {
		return reflection.ResolveRef(ref, recorder.refTable)
	}) {
		recorder.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, message)
	}
	if emitter, ok := formats.LookupForRunType(node); ok {
		emitter.EmitValidateCheck(node.FormatAnnotation, codenode.Argument("v"), recorder)
	}
}

func (recorder *formatProblemRecorder) EmitDiagnostic(code string, args ...string) {
	key := code + "\x00" + strings.Join(args, "\x00")
	if !mockRelevantFormatCodes[code] || recorder.seen[key] {
		return
	}
	recorder.seen[key] = true
	recorder.findings = append(recorder.findings, diskcache.CachedDiagnostic{Code: code, Args: args})
}

func (recorder *formatProblemRecorder) JSEngine() jsengine.Engine { return recorder.sess.opts.JSEngine }
func (recorder *formatProblemRecorder) PatternSampleCount() int {
	return recorder.sess.opts.PatternSampleCount
}

func (recorder *formatProblemRecorder) PatternGenFailure(source, flags string) formats.PatternGenFailure {
	return recorder.sess.patternGenFailures[source+"\x00"+flags]
}
