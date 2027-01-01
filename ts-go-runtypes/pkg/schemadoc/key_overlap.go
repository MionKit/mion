package schemadoc

import (
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// apartFormats never take one text both: `a@b.co` is no uuid. `number` stands for a number key.
var apartFormats = []string{"email", "uuid", "ipv4", "ipv6", "date", "time", "date-time", "number"}

// KeysOverlap reports whether one key may fit both key types. A pair it cannot judge counts as true.
func KeysOverlap(first, second *reflection.RunType) bool {
	if first.Kind == reflection.KindSymbol || second.Kind == reflection.KindSymbol {
		return first.Kind == second.Kind
	}
	a, b := apartFormat(first), apartFormat(second)
	if a != b && a != "" && b != "" {
		return false
	}
	startA, endA := FixedEnds(first)
	startB, endB := FixedEnds(second)
	return endsOverlap(startA, endA, startB, endB) &&
		(a != "number" || maybeNumber(startB, endB)) && (b != "number" || maybeNumber(startA, endA))
}

func apartFormat(key *reflection.RunType) string {
	switch {
	case key.Kind == reflection.KindNumber:
		return "number"
	case key.FormatAnnotation == nil || len(key.Overrides) > 0:
		return ""
	}
	if name := standardFormatName(key.FormatAnnotation); slices.Contains(apartFormats, name) {
		return name
	}
	return ""
}

// FixedEnds are the texts every key of a template starts and ends with, empty for another key.
func FixedEnds(key *reflection.RunType) (start, end string) {
	if texts, _, ok := TemplateParts(key); ok {
		return texts[0], texts[len(texts)-1]
	}
	return "", ""
}

func endsOverlap(startA, endA, startB, endB string) bool {
	return (strings.HasPrefix(startA, startB) || strings.HasPrefix(startB, startA)) &&
		(strings.HasSuffix(endA, endB) || strings.HasSuffix(endB, endA))
}

func maybeNumber(start, end string) bool {
	const digits = "0123456789"
	return (start == "" || strings.Contains("-"+digits, start[:1])) && (end == "" || strings.Contains(digits, end[len(end)-1:]))
}

// ValueGoesFirst: the value of rule fits the one of other, and not the other way round.
func ValueGoesFirst(rule, other *reflection.WrittenRule) bool {
	return rule != nil && other != nil && rule.Fits[other.At] && !other.Fits[rule.At]
}

// OrderKeyRules puts the narrower value first where one key may fit two rules, so the first rule a key fits is right.
// The rest keeps its order. circle has the rules that each wait for another.
func OrderKeyRules(rules []*reflection.RunType, resolve func(*reflection.RunType) *reflection.RunType) (ordered, circle []*reflection.RunType) {
	left := slices.Clone(rules)
	for len(left) > 0 {
		next := slices.IndexFunc(left, func(rule *reflection.RunType) bool {
			return !slices.ContainsFunc(left, func(other *reflection.RunType) bool {
				return ValueGoesFirst(other.WrittenRule, rule.WrittenRule) && KeysOverlap(resolve(other.Index), resolve(rule.Index))
			})
		})
		if next < 0 {
			if circle == nil {
				circle = slices.Clone(left)
			}
			next = 0
		}
		ordered = append(ordered, left[next])
		left = slices.Delete(left, next, next+1)
	}
	return ordered, circle
}
