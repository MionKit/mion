package schemadoc

import (
	"cmp"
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
		(a != "number" || maybeNumber(second)) && (b != "number" || maybeNumber(first))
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

// maybeNumber: a number writes `-1`, `1.5` or `1e+21`, so no text of a template may hold anything else.
func maybeNumber(key *reflection.RunType) bool {
	const digits = "0123456789"
	texts, _, _ := TemplateParts(key)
	for _, text := range texts {
		if strings.Trim(text, digits+".e+-") != "" {
			return false
		}
	}
	start, end := FixedEnds(key)
	return (start == "" || strings.Contains("-"+digits, start[:1])) && (end == "" || strings.Contains(digits, end[len(end)-1:]))
}

// ValueGoesFirst: the value of rule fits the one of other, and not the other way round.
func ValueGoesFirst(rule, other *reflection.WrittenRule) bool {
	return rule != nil && other != nil && rule.Fits[other.At] && !other.Fits[rule.At]
}

// SortKeyRules gives the order every function asks the rules in: by rank, then by key id, so the written order changes
// nothing, and a narrower value before a wider one.
func SortKeyRules(rules []*reflection.RunType, rank func(*reflection.RunType) int, resolve func(*reflection.RunType) *reflection.RunType) []*reflection.RunType {
	if len(rules) <= 1 {
		return rules
	}
	ranked := slices.Clone(rules)
	slices.SortStableFunc(ranked, func(a, b *reflection.RunType) int {
		if order := cmp.Compare(rank(a), rank(b)); order != 0 || a.Index == nil || b.Index == nil {
			return order
		}
		return cmp.Compare(a.Index.ID, b.Index.ID)
	})
	ordered, _ := OrderKeyRules(ranked, resolve)
	return ordered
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
