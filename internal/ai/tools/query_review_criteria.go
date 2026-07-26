package tools

import (
	"SuperBizAgent/internal/ai/rerank"
	"SuperBizAgent/internal/ai/retriever"
	"context"
	"encoding/json"
	"log"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type QueryReviewCriteriaInput struct {
	Query string `json:"query" jsonschema:"description=The query to search review criteria, e.g. 'Go naming convention scoring', 'error handling rules', 'performance best practices'"`
}

type ReviewCriteriaItem struct {
	Content  string                 `json:"content"`
	Metadata map[string]interface{} `json:"metadata"`
}

type QueryReviewCriteriaOutput struct {
	Success bool                 `json:"success" jsonschema:"description=Whether the query was successful"`
	Results []ReviewCriteriaItem `json:"results,omitempty" jsonschema:"description=Relevant review criteria from the knowledge base"`
	Message string               `json:"message" jsonschema:"description=Status message"`
}

// NewQueryReviewCriteriaTool creates a tool that retrieves code review criteria from RAG knowledge base
func NewQueryReviewCriteriaTool() tool.InvokableTool {
	t, err := utils.InferOptionableTool(
		"query_review_criteria",
		"Query code review criteria, scoring rubrics, and best practices from the knowledge base. Use this tool before writing a review to ensure you apply the correct scoring dimensions and review standards. Supports queries about naming conventions, error handling, performance, security, code style, and common Go bug patterns.",
		func(ctx context.Context, input *QueryReviewCriteriaInput, opts ...tool.Option) (output string, err error) {
			log.Printf("Querying review criteria: %s", input.Query)

			rr, err := retriever.NewMilvusRetriever(ctx)
			if err != nil {
				errOutput := QueryReviewCriteriaOutput{
					Success: false,
					Message: "failed to create retriever: " + err.Error(),
				}
				jsonBytes, _ := json.MarshalIndent(errOutput, "", "  ")
				return string(jsonBytes), nil
			}

			resp, err := rr.Retrieve(ctx, input.Query)
			if err != nil {
				errOutput := QueryReviewCriteriaOutput{
					Success: false,
					Message: "retrieval failed: " + err.Error(),
				}
				jsonBytes, _ := json.MarshalIndent(errOutput, "", "  ")
				return string(jsonBytes), nil
			}

			// 对检索结果进行重排
			reranked, rerankErr := rerank.Rerank(ctx, input.Query, resp)
			if rerankErr == nil && len(reranked) > 0 {
				resp = reranked
			}

			var items []ReviewCriteriaItem
			for _, doc := range resp {
				items = append(items, ReviewCriteriaItem{
					Content:  doc.Content,
					Metadata: doc.MetaData,
				})
			}

			respOut := QueryReviewCriteriaOutput{
				Success: true,
				Results: items,
				Message: "Retrieved review criteria successfully",
			}
			jsonBytes, _ := json.MarshalIndent(respOut, "", "  ")
			log.Printf("Retrieved %d review criteria documents", len(items))
			return string(jsonBytes), nil
		})
	if err != nil {
		log.Fatal(err)
	}
	return t
}
