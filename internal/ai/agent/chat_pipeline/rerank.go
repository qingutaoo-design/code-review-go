package chat_pipeline

import (
	"context"
	"fmt"

	"SuperBizAgent/internal/ai/rerank"
	"github.com/cloudwego/eino/schema"
)

// newRerankLambda 对 Milvus 检索结果进行重排
// 输入类型为 map[string]any，由于 graph 中有两个前驱节点：
//   - MilvusRetriever（output key "documents"）→ []*schema.Document
//   - InputToRag（无 output key，key 为节点名 "InputToRag"）→ string (query)
//
// 输出：重排后的 []*schema.Document
func newRerankLambda(ctx context.Context, input map[string]any, opts ...any) (output []*schema.Document, err error) {
	// 提取文档
	docsAny, ok := input["documents"]
	if !ok {
		return nil, fmt.Errorf("rerank: no documents in input")
	}
	docs, ok := docsAny.([]*schema.Document)
	if !ok || len(docs) == 0 {
		// 没有文档时直接返回空
		return docs, nil
	}

	// 提取用户查询
	queryAny, ok := input["InputToRag"]
	if !ok {
		// 没有查询时直接返回原文档
		return docs, nil
	}
	query, ok := queryAny.(string)
	if !ok {
		return docs, nil
	}

	// 执行重排
	reranked, err := rerank.Rerank(ctx, query, docs)
	if err != nil {
		// 重排失败时不阻断，返回原顺序
		return docs, nil
	}

	return reranked, nil
}
