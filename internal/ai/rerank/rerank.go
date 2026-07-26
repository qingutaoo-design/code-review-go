package rerank

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"

	"github.com/cloudwego/eino/schema"
	"github.com/gogf/gf/v2/frame/g"
)

// Config 读取自 config.yaml 的 rerank_model 配置段
type Config struct {
	APIKey  string
	BaseURL string
	Model   string
	TopN    int
}

// RerankRequest 请求阿里百炼 Rerank API 的结构
type RerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n,omitempty"`
}

// RerankResultItem API 返回的单个结果
type RerankResultItem struct {
	Index           int     `json:"index"`
	RelevanceScore float64 `json:"relevance_score"`
}

// RerankResponse API 返回的整体响应
type RerankResponse struct {
	ID      string            `json:"id"`
	Object  string            `json:"object"`
	Model   string            `json:"model"`
	Results []RerankResultItem `json:"results"`
}

// loadConfig 从 config.yaml 读取 rerank 配置
func loadConfig(ctx context.Context) (*Config, error) {
	apiKey, err := g.Cfg().Get(ctx, "rerank_model.api_key")
	if err != nil {
		return nil, fmt.Errorf("rerank_model.api_key not found in config: %w", err)
	}
	baseURL, err := g.Cfg().Get(ctx, "rerank_model.base_url")
	if err != nil {
		return nil, fmt.Errorf("rerank_model.base_url not found in config: %w", err)
	}
	model, err := g.Cfg().Get(ctx, "rerank_model.model")
	if err != nil {
		return nil, fmt.Errorf("rerank_model.model not found in config: %w", err)
	}
	topN := g.Cfg().MustGet(ctx, "rerank_model.top_n", 5).Int()

	return &Config{
		APIKey:  apiKey.String(),
		BaseURL: baseURL.String(),
		Model:   model.String(),
		TopN:    topN,
	}, nil
}

// Rerank 对检索结果进行重排，返回按相关性排序后的文档
// query: 用户原始查询
// docs: 从向量数据库检索到的候选文档
// 返回值: 按相关性降序排列的文档（最多保留 topN 篇）
func Rerank(ctx context.Context, query string, docs []*schema.Document) ([]*schema.Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}

	cfg, err := loadConfig(ctx)
	if err != nil {
		// 配置不存在时不阻断流程，直接返回原顺序
		return docs, nil
	}

	// 提取文档文本
	docTexts := make([]string, len(docs))
	for i, doc := range docs {
		docTexts[i] = doc.Content
	}

	// 构建请求
	reqBody := RerankRequest{
		Model:     cfg.Model,
		Query:     query,
		Documents: docTexts,
	}

	if cfg.TopN > 0 && cfg.TopN < len(docs) {
		reqBody.TopN = cfg.TopN
	}

	bodyBytes, _ := json.Marshal(reqBody)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("rerank: create request failed: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("rerank: http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("rerank: read response failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rerank: API returned status %d: %s", resp.StatusCode, string(respBodyBytes))
	}

	var rerankResp RerankResponse
	if err := json.Unmarshal(respBodyBytes, &rerankResp); err != nil {
		return nil, fmt.Errorf("rerank: parse response failed: %w", err)
	}

	// 按 relevance_score 降序排列结果
	results := rerankResp.Results
	sort.Slice(results, func(i, j int) bool {
		return results[i].RelevanceScore > results[j].RelevanceScore
	})

	// 按重排后的顺序重组文档
	reranked := make([]*schema.Document, 0, len(results))
	for _, result := range results {
		if result.Index >= 0 && result.Index < len(docs) {
			reranked = append(reranked, docs[result.Index])
		}
	}

	return reranked, nil
}
