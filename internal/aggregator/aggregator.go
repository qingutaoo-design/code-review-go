package aggregator

import (
	"codemate-review/internal/model"
)

// ResultAggregator filters, deduplicates, ranks, and caps review comments
// to produce a final ReviewResult with computed scores.
type ResultAggregator struct {
	MinConfidence int
	MaxComments   int
}

// NewResultAggregator creates an aggregator with the given thresholds.
func NewResultAggregator(minConfidence, maxComments int) *ResultAggregator {
	return &ResultAggregator{
		MinConfidence: minConfidence,
		MaxComments:   maxComments,
	}
}

// Aggregate processes a raw set of comments through the full pipeline:
//  1. Filter by min confidence
//  2. Deduplicate (keep highest confidence per file+line+category)
//  3. Rank by severity*1000 + confidence descending
//  4. Cap at maxComments
//  5. Compute scores and return ReviewResult
func (ra *ResultAggregator) Aggregate(headSha string, comments []model.ReviewComment, tokensUsed int, durationMs int64) model.ReviewResult {
	// Step 1: Filter by minimum confidence
	filtered := make([]model.ReviewComment, 0, len(comments))
	for _, c := range comments {
		if c.Confidence >= ra.MinConfidence {
			filtered = append(filtered, c)
		}
	}

	// Step 2: Deduplicate
	deduped := deduplicate(filtered)

	// Step 3: Rank by severity*1000 + confidence descending
	rank(deduped)

	// Step 4: Cap at maxComments
	if len(deduped) > ra.MaxComments {
		deduped = deduped[:ra.MaxComments]
	}

	// Step 5: Build result with computed scores
	return model.NewReviewResult(headSha, deduped, tokensUsed, durationMs)
}

// AggregateFromAgents collects comments from multiple agent sources,
// then runs the full aggregation pipeline.
func (ra *ResultAggregator) AggregateFromAgents(headSha string, agentComments map[string][]model.ReviewComment, tokensUsed int, durationMs int64) model.ReviewResult {
	var all []model.ReviewComment
	for _, comments := range agentComments {
		all = append(all, comments...)
	}
	return ra.Aggregate(headSha, all, tokensUsed, durationMs)
}
