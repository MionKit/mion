// Package closest finds the known name a mistyped one most likely meant, for "did you mean" hints.
package closest

import "strings"

// Name returns the candidate nearest to unknown, or "" when none is close.
func Name(unknown string, candidates []string) string {
	if unknown == "" {
		return ""
	}
	best, bestDistance := "", 0
	for _, candidate := range candidates {
		distance := editDistance(strings.ToLower(unknown), strings.ToLower(candidate))
		// Roughly a quarter of the name may be wrong, never more than 3 edits.
		if distance > min(len(candidate)/4+1, 3) {
			continue
		}
		if best == "" || distance < bestDistance || (distance == bestDistance && candidate < best) {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// editDistance counts added, dropped, changed and swapped letters between two short ASCII names.
func editDistance(unknown, candidate string) int {
	rows := make([][]int, len(unknown)+1)
	for i := range rows {
		rows[i] = make([]int, len(candidate)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(unknown); i++ {
		for j := 1; j <= len(candidate); j++ {
			cost := 1
			if unknown[i-1] == candidate[j-1] {
				cost = 0
			}
			rows[i][j] = min(rows[i][j-1]+1, rows[i-1][j]+1, rows[i-1][j-1]+cost)
			if i > 1 && j > 1 && unknown[i-1] == candidate[j-2] && unknown[i-2] == candidate[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(unknown)][len(candidate)]
}
