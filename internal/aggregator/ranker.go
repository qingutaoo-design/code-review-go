package aggregator

import (
	"codemate-review/internal/model"
	"sort"
)

// rankScore computes a sort key for a ReviewComment.
// Higher values = more important. Uses severity*1000 + confidence.
func rankScore(c model.ReviewComment) int {
	return int(c.Severity)*1000 + c.Confidence
}

// rank sorts comments by severity*1000 + confidence descending (most important first).
func rank(comments []model.ReviewComment) {
	sort.Slice(comments, func(i, j int) bool {
		return rankScore(comments[i]) > rankScore(comments[j])
	})
}
