package aggregator

import (
	"codemate-review/internal/model"
	"fmt"
)

// dedupKey returns a unique key for a ReviewComment based on filePath, line, and category.
// Comments on the same file + line + category are considered duplicates.
func dedupKey(c model.ReviewComment) string {
	return fmt.Sprintf("%s:%d:%s", c.FilePath, c.Line, c.Category)
}

// deduplicate removes duplicate comments keeping the one with the highest confidence.
// key = filePath + ":" + line + ":" + category.
func deduplicate(comments []model.ReviewComment) []model.ReviewComment {
	if len(comments) == 0 {
		return nil
	}

	best := make(map[string]int) // dedupKey -> index in result
	var result []model.ReviewComment

	for _, c := range comments {
		key := dedupKey(c)
		if idx, exists := best[key]; exists {
			// Keep the one with higher confidence
			if c.Confidence > result[idx].Confidence {
				result[idx] = c
			}
		} else {
			best[key] = len(result)
			result = append(result, c)
		}
	}

	return result
}
