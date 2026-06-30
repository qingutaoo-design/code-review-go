package rag

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// GTEReranker scores code chunks using a cross-encoder style similarity
// between the query and each chunk's code text. Higher score = more relevant.
type GTEReranker struct {
	embeddingService *EmbeddingService
}

// RerankedChunk pairs a CodeChunk with its reranking score.
type RerankedChunk struct {
	Chunk       CodeChunk
	RerankScore float64
}

// NewGTEReranker creates a new GTE reranker.
func NewGTEReranker(embeddingSvc *EmbeddingService) *GTEReranker {
	return &GTEReranker{
		embeddingService: embeddingSvc,
	}
}

// Rerank computes similarity scores between a query and multiple candidate chunks
// using cosine similarity of their embeddings (GTE-style).
func (r *GTEReranker) Rerank(ctx context.Context, query string, chunks []CodeChunk) ([]RerankedChunk, error) {
	if len(chunks) == 0 {
		return nil, nil
	}

	// Embed the query
	queryVec, err := r.embeddingService.Embed(query)
	if err != nil {
		return nil, fmt.Errorf("failed to embed query for reranking: %w", err)
	}
	queryNorm := NormalizeVector(queryVec)

	// Embed all chunk codes
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Code
	}

	embeddings, err := r.embeddingService.BatchEmbed(texts)
	if err != nil {
		return nil, fmt.Errorf("failed to embed chunks for reranking: %w", err)
	}

	// Compute cosine similarity
	reranked := make([]RerankedChunk, len(chunks))
	for i, chunk := range chunks {
		chunkNorm := NormalizeVector(embeddings[i])
		sim := cosineSimilarity(queryNorm, chunkNorm)
		reranked[i] = RerankedChunk{
			Chunk:       chunk,
			RerankScore: sim,
		}
	}

	// Sort by rerank score descending
	sort.Slice(reranked, func(i, j int) bool {
		return reranked[i].RerankScore > reranked[j].RerankScore
	})

	return reranked, nil
}

// cosineSimilarity computes the cosine similarity between two normalized vectors.
func cosineSimilarity(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	return dot
}

// CodeRetriever embeds a query, searches Milvus for similar code chunks,
// and optionally reranks them using GTE-style embedding similarity.
type CodeRetriever struct {
	embeddingService *EmbeddingService
	milvusClient     *MilvusClient
	reranker         *GTEReranker
	topK             int
}

// NewCodeRetriever creates a new CodeRetriever.
func NewCodeRetriever(embeddingSvc *EmbeddingService, milvusCli *MilvusClient, topK int) *CodeRetriever {
	return &CodeRetriever{
		embeddingService: embeddingSvc,
		milvusClient:     milvusCli,
		reranker:         NewGTEReranker(embeddingSvc),
		topK:             topK,
	}
}

// Retrieve embeds the query, searches Milvus, and returns similar code chunks.
// If rerank is true, it applies GTE-style reranking for improved relevance.
func (cr *CodeRetriever) Retrieve(ctx context.Context, query string, rerank bool) ([]RerankedChunk, error) {
	// Step 1: Embed the query
	queryVec, err := cr.embeddingService.Embed(query)
	if err != nil {
		return nil, fmt.Errorf("failed to embed query: %w", err)
	}

	// Step 2: Normalize for cosine similarity search
	searchVec := entity.FloatVector(NormalizeVector(queryVec))

	// Step 3: Search Milvus (request more candidates if reranking)
	searchTopK := cr.topK
	if rerank {
		searchTopK = int(math.Min(float64(cr.topK*3), 100))
	}

	chunks, err := cr.milvusClient.Search(ctx, searchVec, searchTopK)
	if err != nil {
		return nil, fmt.Errorf("failed to search Milvus: %w", err)
	}
	if len(chunks) == 0 {
		return nil, nil
	}

	// Step 4: Optionally rerank
	if rerank {
		return cr.reranker.Rerank(ctx, query, chunks)
	}

	// Return as-is with Milvus distance score
	result := make([]RerankedChunk, len(chunks))
	for i, chunk := range chunks {
		result[i] = RerankedChunk{
			Chunk:       chunk,
			RerankScore: chunk.Score,
		}
	}
	return result, nil
}

// RetrieveSimilarMethods is a convenience method that searches for code similar
// to a specific method signature or code snippet.
func (cr *CodeRetriever) RetrieveSimilarMethods(ctx context.Context, codeSnippet string, topK int) ([]RerankedChunk, error) {
	originalTopK := cr.topK
	cr.topK = topK
	defer func() { cr.topK = originalTopK }()

	return cr.Retrieve(ctx, codeSnippet, true)
}
