package resolver

import (
	"slices"
	"strconv"
	"strings"
	"sync"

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

// Every call reports the wrong formats its type reaches, whatever its functions read; Dedupe drops repeats.
// A refused format an earlier diagnostic explains is not reported again at that call.
func (sess *Session) siteFormatDiagnostics(sites []protocol.Site, earlier []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	if sess == nil || sess.cache == nil {
		return nil
	}
	// The checks count generated samples, and a scan of the whole program can add types after the last call.
	sess.enrichPatternSamples()
	refTable := sess.cache.NodesView()
	refused, joined, severalKeyRules, infinite, wrong, wrongValues := sess.checkFormats(refTable)
	refusedMembers := sess.cache.RefusedEnumMembers()
	if !refused && !joined && !severalKeyRules && !infinite && len(wrong) == 0 && len(wrongValues) == 0 && len(refusedMembers) == 0 {
		return nil
	}
	explained := map[string]bool{}
	for _, diagnostic := range earlier {
		for _, key := range diagnostic.ExplainsRefusals {
			explained[key] = true
		}
	}
	var out []diagnostics.Diagnostic
	for _, site := range sites {
		root := refTable[site.ID]
		if root == nil {
			continue
		}
		recorder := newFormatProblemRecorder(sess, refTable)
		reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
			if refused {
				recorder.checkRefused(node, explained[refusalKey(site.File, site.Pos, node.FormatAnnotation.Refused())])
			}
			for _, finding := range wrong[node.ID] {
				recorder.EmitDiagnostic(finding.Code, finding.Args...)
			}
			return reflection.WalkContinue
		})
		// A registration takes its data from the handler, not from the class.
		if joined && site.ClassReg == nil {
			recorder.findings = append(recorder.findings, sess.joinedObjects(root, refTable)...)
		}
		if severalKeyRules {
			recorder.findings = append(recorder.findings, sess.keyRuleConflicts(root, refTable)...)
		}
		if infinite {
			recorder.findings = append(recorder.findings, sess.infiniteValues(root, site.Demand, refTable)...)
		}
		if len(wrongValues) > 0 {
			recorder.valueProblems(root, wrongValues)
		}
		enumProblems := enumsWithoutValues(root, refTable, refusedMembers)
		if len(recorder.findings) == 0 && len(enumProblems) == 0 {
			continue
		}
		diagSite := diagnostics.Site{FilePath: site.File}
		if sourceFile, err := sess.sourceFile(site.File); err == nil && sourceFile != nil {
			diagSite.StartLine, diagSite.StartCol = textpos.LineCol(sourceFile, site.Pos)
		}
		for _, finding := range recorder.findings {
			out = append(out, diagnostics.New(finding.Code, diagSite, finding.Args...))
		}
		for _, problem := range enumProblems {
			problem.Site = diagSite
			out = append(out, *problem)
		}
	}
	return out
}

// checkFormats flags what each site must then look for; wrong and wrongValues have the other problems by id.
func (sess *Session) checkFormats(refTable map[string]*reflection.RunType) (refused, joined, severalKeyRules, infinite bool, wrong map[string][]diskcache.CachedDiagnostic, wrongValues map[string][]string) {
	if sess.formatProblems == nil {
		sess.formatProblems = map[string][]diskcache.CachedDiagnostic{}
	}
	wrong, wrongValues = map[string][]diskcache.CachedDiagnostic{}, map[string][]string{}
	noValue := sync.OnceValue(func() map[string]bool { return reflection.NoValueIDs(refTable) })
	for id, node := range refTable {
		if objects, _ := node.FormatAnnotation.Join(); objects != nil {
			joined = true
		} else if node.FormatAnnotation.Refused() != "" {
			refused = true
		}
		joined = joined || reflection.ExtendedBuiltin(node, func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }) != ""
		severalKeyRules = severalKeyRules || node.WrittenRule != nil
		infinite = infinite || len(infiniteValuesOf(node)) > 0
		findings, checked := sess.formatProblems[id]
		if !checked {
			recorder := newFormatProblemRecorder(sess, refTable)
			recorder.check(node)
			if len(node.Contains) > 0 && len(recorder.findings) == 0 {
				if message := typefunctions.ContainsNoValue(node, noValue(), func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) }); message != "" {
					recorder.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, message)
				}
			}
			findings = recorder.findings
			if !slices.ContainsFunc(findings, func(finding diskcache.CachedDiagnostic) bool { return diagnostics.IsTransient(finding.Code) }) {
				sess.formatProblems[id] = findings
			}
		}
		if len(findings) > 0 {
			wrong[id] = findings
		}
		messages := typefunctions.JoinedTemplateProblems(node)
		// A wrong pattern has its own error, and running it may take long.
		if len(findings) == 0 {
			messages = append(messages, sess.literalProblems(node)...)
		}
		messages = append(messages, typefunctions.UnreachedRewrites(node, func(ref *reflection.RunType) *reflection.RunType { return reflection.ResolveRef(ref, refTable) })...)
		if len(messages) > 0 {
			wrongValues[id] = messages
		}
	}
	return refused, joined, severalKeyRules, infinite, wrong, wrongValues
}

// valueProblems skips record keys: they are never rewritten, and a record without any is valid.
func (recorder *formatProblemRecorder) valueProblems(root *reflection.RunType, wrong map[string][]string) {
	withoutKeys := func(ref *reflection.RunType) *reflection.RunType {
		node := reflection.ResolveRef(ref, recorder.refTable)
		if node == nil {
			return nil
		}
		values := node.WithoutOrigins()
		values.Index, values.PropNames, values.PatternProps = nil, nil, nil
		for _, check := range node.PatternProps {
			values.PatternProps = append(values.PatternProps, &reflection.PatternPropCheck{Value: check.Value})
		}
		return values
	}
	const listed = 5
	fixed := 0
	reflection.WalkGraphResolved(withoutKeys(root), withoutKeys, func(node *reflection.RunType) reflection.WalkAction {
		member := recorder.members[node.ID]
		messages := wrong[node.ID]
		if node.Kind == reflection.KindLiteral && len(messages) > 0 {
			if fixed++; fixed > listed {
				messages = nil
			}
		}
		for _, message := range messages {
			recorder.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, member+message)
		}
		recorder.nameParts(node, member)
		return reflection.WalkSkipBrand
	})
	if fixed > listed {
		recorder.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, "fixed values that do not fit the format they are joined with, and are not listed: "+strconv.Itoa(fixed-listed))
	}
}

// literalProblems runs the joined format on a fixed value; undecided means no message.
func (sess *Session) literalProblems(node *reflection.RunType) []string {
	body, pureFns := typefunctions.LiteralCheck(node)
	engine := sess.opts.JSEngine
	if body == "" || engine == nil {
		return nil
	}
	helpers, ok := sess.pureFnFactories(pureFns)
	if !ok {
		return nil
	}
	if sess.undecidedValues[helpers+body] {
		return nil
	}
	verdict, err := engine.CheckRewrites(helpers+body, []string{""})
	if err != nil || verdict.TimedOut != "" {
		if sess.undecidedValues == nil {
			sess.undecidedValues = map[string]bool{}
		}
		sess.undecidedValues[helpers+body] = true
	}
	if err != nil || len(verdict.Broken) == 0 {
		return nil
	}
	return []string{typefunctions.LiteralProblem(node, verdict.Broken[0].Rule, verdict.Broken[0].Becomes)}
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

func newFormatProblemRecorder(sess *Session, refTable map[string]*reflection.RunType) *formatProblemRecorder {
	return &formatProblemRecorder{ScratchEmitContext: formats.NewScratchEmitContext(), sess: sess, refTable: refTable, seen: map[string]bool{}, members: map[string]string{}}
}

// checkRefused reports a refused format once, under the first member that holds it.
func (recorder *formatProblemRecorder) checkRefused(node *reflection.RunType, explained bool) {
	member := recorder.members[node.ID]
	objects, _ := node.FormatAnnotation.Join()
	if reason := node.FormatAnnotation.Refused(); reason != "" && objects == nil && !explained {
		recorder.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, member+reason)
	}
	recorder.nameParts(node, member)
}

// nameParts names node's parts after the first member that holds them, for the message.
func (recorder *formatProblemRecorder) nameParts(node *reflection.RunType, member string) {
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
		// A format with another mistake may not run.
		if len(recorder.findings) == 0 {
			recorder.checkRewrittenSamples(node, emitter)
		}
	} else if emitter, ok := typefunctions.LiteralFormat(node); ok {
		emitter.EmitValidateCheck(node.FormatAnnotation, codenode.Argument("v"), recorder)
		// Nothing uses the samples of a fixed value.
		recorder.findings = slices.DeleteFunc(recorder.findings, func(finding diskcache.CachedDiagnostic) bool {
			return !slices.Contains([]string{diagnostics.CodeFMTInvalidParams, diagnostics.CodeFMTPatternUnsafe, diagnostics.CodeFMTPatternUnreadable}, finding.Code)
		})
	}
}

func (recorder *formatProblemRecorder) EmitDiagnostic(code string, args ...string) {
	key := code + "\x00" + strings.Join(args, "\x00")
	if recorder.seen[key] {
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
