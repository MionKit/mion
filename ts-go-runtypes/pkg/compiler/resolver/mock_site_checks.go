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

// mockRelevantFormatCodes make a mock throw or come out invalid; a site may have no validator to raise them.
var mockRelevantFormatCodes = map[string]bool{
	diagnostics.CodeFMTInvalidParams:    true,
	diagnostics.CodeFMTSampleBounds:     true,
	diagnostics.CodeFMTSampleMismatch:   true,
	diagnostics.CodeFMTSampleGenFailed:  true,
	diagnostics.CodeFMTPatternTimeout:   true,
	diagnostics.CodeFMTMissingJsRuntime: true,
	diagnostics.CodeFMTGeneratorInvalid: true,
}

// siteFormatDiagnostics must run after enrichPatternSamples, so a generated sample pool counts.
// The mock walks the whole graph, so every reachable format is checked; Dedupe drops the same report from a validator.
// earlier holds the scan's diagnostics: a refused format one of them already explains is not reported again in that file.
func (sess *Session) siteFormatDiagnostics(sites []protocol.Site, earlier []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	if sess == nil || sess.cache == nil {
		return nil
	}
	refTable := sess.cache.NodesView()
	// Even a call that checks nothing reports a refused format; without one, only mocks need a walk.
	refused := false
	for _, node := range refTable {
		refused = refused || node.FormatAnnotation.Refused() != ""
	}
	explained := map[string]bool{}
	for _, diagnostic := range earlier {
		if diagnostic.RefusedFormat != "" {
			explained[diagnostic.Site.FilePath+"\x00"+diagnostic.RefusedFormat] = true
		}
	}
	var out []diagnostics.Diagnostic
	for _, site := range sites {
		root := refTable[site.ID]
		if root == nil || !refused && !isMockSite(site) {
			continue
		}
		recorder := &formatProblemRecorder{ScratchEmitContext: formats.NewScratchEmitContext(), sess: sess, refTable: refTable, seen: map[string]bool{}, members: map[string]string{}}
		reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
			if refused {
				recorder.checkRefused(node, explained[site.File+"\x00"+node.FormatAnnotation.Refused()])
			}
			if isMockSite(site) {
				recorder.check(node)
			}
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

// isMockSite: only a mock demands functions beside the type's own entry.
func isMockSite(site protocol.Site) bool {
	return site.ID != "" && site.InjectsTypeEntry() && len(site.Demand) > 0
}

// formatProblemRecorder keeps only diagnostics: the scratch context discards emitted code and hoisted declarations.
type formatProblemRecorder struct {
	*formats.ScratchEmitContext
	sess     *Session
	refTable map[string]*reflection.RunType
	findings []diskcache.CachedDiagnostic
	seen     map[string]bool
	members  map[string]string
}

// checkRefused reports a refused format once, under the first member that holds it.
func (recorder *formatProblemRecorder) checkRefused(node *reflection.RunType, explained bool) {
	member := recorder.members[node.ID]
	if reason := node.FormatAnnotation.Refused(); reason != "" && !explained {
		recorder.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, member+reason)
	}
	if node.Name != "" {
		member = "`" + node.Name + "`: "
	}
	node.EachRefSlot(func(slot *reflection.RunType) {
		if child := reflection.ResolveRef(slot, recorder.refTable); child != nil && recorder.members[child.ID] == "" {
			recorder.members[child.ID] = member
		}
	})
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
