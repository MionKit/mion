package resolver

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnindex"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// checkRewrittenSamples reports the written samples the format's own rewrite makes invalid: a mock returns them rewritten.
func (recorder *formatProblemRecorder) checkRewrittenSamples(node *reflection.RunType, emitter formats.Emitter) {
	sampler, ok := emitter.(formats.Sampler)
	// Only the run time knows what a user's own function does.
	if !ok || node.Overrides["formatTransform"] != "" || node.Overrides["validate"] != "" {
		return
	}
	samples, judged := sampler.WrittenSamples(node.FormatAnnotation.Params, func(source string) bool {
		_, generated := recorder.sess.patternSeedBasis[node.ID+"\x00"+source]
		return generated
	})
	if len(samples) == 0 {
		return
	}
	body, pureFns := formats.RewriteCheck(emitter, &reflection.FormatAnnotation{Name: node.FormatAnnotation.Name, Params: judged})
	if body == "" {
		return
	}
	helpers, ok := recorder.sess.pureFnFactories(pureFns)
	if !ok {
		return
	}
	check := "samples " + quotedList(samples)
	engine := recorder.JSEngine()
	if engine == nil {
		recorder.EmitDiagnostic(diagnostics.CodeFMTMissingJsRuntime, check, "no JS engine configured")
		return
	}
	verdict, err := engine.CheckRewrites(helpers+body, samples)
	switch {
	case err != nil:
		recorder.EmitDiagnostic(diagnostics.CodeFMTMissingJsRuntime, check, err.Error())
	case verdict.TimedOut != "":
		recorder.EmitDiagnostic(diagnostics.CodeFMTPatternTimeout, check, verdict.TimedOut)
	case len(verdict.Broken) > 0:
		var messages []string
		for _, broken := range verdict.Broken {
			messages = append(messages, "`transform` turns "+jsquote.Double(broken.Sample)+" into "+jsquote.Double(broken.Becomes)+", which breaks `"+broken.Rule+"`")
		}
		recorder.EmitDiagnostic(diagnostics.CodeFMTSampleBounds, strings.Join(messages, "; "))
	}
}

func quotedList(texts []string) string {
	quoted := make([]string, len(texts))
	for index, text := range texts {
		quoted[index] = jsquote.Double(text)
	}
	return strings.Join(quoted, ", ")
}

// pureFnFactories declares the `utl` a body reads its helpers from; false when one is not installed, which has its own error.
func (sess *Session) pureFnFactories(ids []string) (string, bool) {
	var demands []purefnindex.Demand
	for _, id := range ids {
		demands = append(demands, purefnindex.Demand{ID: id, FromDir: sess.Program.Cwd})
	}
	found := sess.pureFnIndex.Closure(demands)
	if len(found.Unresolved) > 0 || len(found.Missing) > 0 {
		return "", false
	}
	var code strings.Builder
	code.WriteString("const made={},factories={")
	for _, entry := range found.Entries {
		code.WriteString(jsquote.Double(entry.ID) + ":function(" + strings.Join(entry.ParamNames, ",") + "){" + entry.Code + "},")
	}
	code.WriteString("},utl={getPureFn:id=>made[id]??=factories[id](utl)};")
	return code.String(), true
}
