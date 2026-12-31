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
	if domainHasNames(params) {
		return joinedSamples(params, isGenerated, samplePart{key: "names", filler: "example"}, ".", samplePart{key: "tld", filler: "com"})
	}
	return writtenPool(params, isGenerated), params
}

func (emailEmitter) WrittenSamples(params map[string]any, isGenerated func(source string) bool) ([]string, map[string]any) {
	if emailHasParts(params) {
		return joinedSamples(params, isGenerated, samplePart{key: "localPart", filler: "user"}, "@", samplePart{key: "domain", filler: "example.com"})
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

type samplePart struct{ key, filler string }

// joinedSamples puts each sample of one part beside the first of the other.
func joinedSamples(params map[string]any, isGenerated func(source string) bool, left samplePart, separator string, right samplePart) ([]string, map[string]any) {
	judged, written := maps.Clone(params), false
	samplesOf := func(part samplePart) []string {
		own, _ := params[part.key].(map[string]any)
		samples := writtenPool(own, isGenerated)
		if domainHasNames(own) {
			samples, own = joinedSamples(own, isGenerated, samplePart{key: "names", filler: "example"}, ".", samplePart{key: "tld", filler: "com"})
		}
		if len(samples) == 0 {
			judged[part.key] = map[string]any{formats.TransformParamsKey: own[formats.TransformParamsKey]}
			return []string{part.filler}
		}
		judged[part.key], written = own, true
		return samples
	}
	lefts, rights := samplesOf(left), samplesOf(right)
	if !written {
		return nil, params
	}
	var whole []string
	for _, sample := range lefts {
		whole = append(whole, sample+separator+rights[0])
	}
	for _, sample := range rights[1:] {
		whole = append(whole, lefts[0]+separator+sample)
	}
	return whole, judged
}
