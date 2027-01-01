package runtype

import (
	"cmp"
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// fixedOrder sorts a union's members by id text: the union's id is the same texts, so equal ids always mean equal orders.
func (cache *Cache) fixedOrder(members []*reflection.RunType) []string {
	ids := make([]string, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.ID)
	}
	slices.SortStableFunc(ids, func(left, right string) int { return compareIDTexts(cache.byID[left], cache.byID[right]) })
	return slices.Compact(ids)
}

// compareIDTexts compares bytes, and a run of digits as one number: `2` before `10`, kind 5 before kind 2001.
// Only equal texts compare equal.
func compareIDTexts(left, right string) int {
	leftRest, rightRest := left, right
	for leftRest != "" && rightRest != "" {
		leftDigits, rightDigits := leadingDigits(leftRest), leadingDigits(rightRest)
		if leftDigits != "" && rightDigits != "" {
			leftNumber, rightNumber := strings.TrimLeft(leftDigits, "0"), strings.TrimLeft(rightDigits, "0")
			if order := cmp.Or(cmp.Compare(len(leftNumber), len(rightNumber)), cmp.Compare(leftNumber, rightNumber)); order != 0 {
				return order
			}
			leftRest, rightRest = leftRest[len(leftDigits):], rightRest[len(rightDigits):]
			continue
		}
		if leftRest[0] != rightRest[0] {
			return cmp.Compare(leftRest[0], rightRest[0])
		}
		leftRest, rightRest = leftRest[1:], rightRest[1:]
	}
	// Texts that differ only by leading zeros end together.
	return cmp.Or(cmp.Compare(len(leftRest), len(rightRest)), cmp.Compare(left, right))
}

func leadingDigits(text string) string {
	end := 0
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	return text[:end]
}
