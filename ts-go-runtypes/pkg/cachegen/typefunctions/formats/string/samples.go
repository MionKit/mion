package string

import (
	"maps"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

func (stringFormatEmitter) WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any) {
	return writtenPool(params, isGenerated), params
}

func (urlEmitter) WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any) {
	return writtenPool(params, isGenerated), params
}

func (domainEmitter) WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any) {
	samples, judged, _ := domainSamples(params, isGenerated)
	return samples, judged
}

func (emailEmitter) WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any) {
	if emailHasParts(params) {
		samples, judged, _ := joinedSamples(params, isGenerated, samplePart{key: "localPart", filler: "user"}, "@", samplePart{key: "domain", filler: "example.com"})
		return samples, judged
	}
	return writtenPool(params, isGenerated), params
}

// writtenPool is what a mock draws from, without samples the build made.
func writtenPool(params map[string]any, isGenerated func(source string) bool) []string {
	pattern, _ := params["pattern"].(map[string]any)
	source, _ := pattern["source"].(string)
	if _, _, hasValues := readValuesParam(params, "allowedValues"); !hasValues && len(samplesFromValue(params["mockSamples"])) == 0 && isGenerated(source) {
		return nil
	}
	return lengthSurvivors(params, sampleDrawPool(params))
}

// domainSamples also serves the local part of an email, which has no names. noFiller: each part has samples of its own.
func domainSamples(params map[string]any, isGenerated func(source string) bool) (samples []string, judged map[string]any, noFiller bool) {
	if domainHasNames(params) && !hasAllowedValues(params) {
		return joinedSamples(params, isGenerated, samplePart{key: "names", filler: "example"}, ".", samplePart{key: "tld", filler: "com"})
	}
	return writtenPool(params, isGenerated), params, true
}

type samplePart struct{ key, filler string }

// joinedSamples puts each sample of one part beside the first of the other.
func joinedSamples(params map[string]any, isGenerated func(source string) bool, left samplePart, separator string, right samplePart) (whole []string, judged map[string]any, noFiller bool) {
	judged, noFiller = maps.Clone(params), true
	written := false
	samplesOf := func(part samplePart) []string {
		own, _ := params[part.key].(map[string]any)
		samples, judgedPart, partNoFiller := domainSamples(own, func(source string) bool { return isGenerated(part.key + "\x00" + source) })
		if len(samples) == 0 {
			noFiller = false
			judged[part.key] = map[string]any{formats.TransformParamsKey: own[formats.TransformParamsKey]}
			return []string{part.filler}
		}
		judged[part.key], written, noFiller = judgedPart, true, noFiller && partNoFiller
		return samples
	}
	lefts, rights := samplesOf(left), samplesOf(right)
	if !written {
		return nil, params, false
	}
	if !noFiller {
		// A mock puts another value where the filler is, so the rules of the whole say nothing.
		maps.DeleteFunc(judged, func(key string, _ any) bool {
			return key != left.key && key != right.key && key != formats.TransformParamsKey
		})
	}
	for _, sample := range lefts {
		whole = append(whole, sample+separator+rights[0])
	}
	for _, sample := range rights[1:] {
		whole = append(whole, lefts[0]+separator+sample)
	}
	return whole, judged, noFiller
}
