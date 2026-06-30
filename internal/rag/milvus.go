package rag

import (
	"context"
	"fmt"
	"time"

	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// MilvusClient wraps the Milvus Go SDK for vector similarity search.
// It handles collection lifecycle, index creation, insert, and search operations.
type MilvusClient struct {
	client.Client
	collectionName string
	dimension      int
}

// CodeChunk represents a code snippet stored in Milvus, returned from search results.
type CodeChunk struct {
	ID         int64   `json:"id"`
	FilePath   string  `json:"file_path"`
	TypeName   string  `json:"class_name"`
	MethodName string  `json:"method_name"`
	Code       string  `json:"code"`
	Language   string  `json:"language"`
	StartLine  int     `json:"start_line"`
	EndLine    int     `json:"end_line"`
	Score      float64 `json:"score"`
}

// NewMilvusClient creates a new Milvus client and connects to the cluster.
func NewMilvusClient(ctx context.Context, address, collectionName string, dimension int) (*MilvusClient, error) {
	c, err := client.NewClient(ctx, client.Config{
		Address: address,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Milvus at %s: %w", address, err)
	}

	return &MilvusClient{
		Client:         c,
		collectionName: collectionName,
		dimension:      dimension,
	}, nil
}

// InitCollection creates the collection with an IVF_FLAT index if it does not exist.
// Fields:
//   - id (int64, primary key, auto-ID)
//   - embedding (floatVector, dim = dimension)
//   - file_path (varchar, max 512)
//   - class_name (varchar, max 256)
//   - method_name (varchar, max 256)
//   - code (varchar, max 8192)
//   - language (varchar, max 32)
//   - start_line (int64)
//   - end_line (int64)
func (mc *MilvusClient) InitCollection(ctx context.Context) error {
	exists, err := mc.Client.HasCollection(ctx, mc.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}
	if exists {
		return nil // already exists
	}

	schema := &entity.SchemaEntity{
		CollectionName: mc.collectionName,
		Description:    "Code chunks with embeddings for semantic code search",
		AutoID:         true,
		Fields: []*entity.Field{
			{
				Name:       "id",
				DataType:   entity.FieldTypeInt64,
				PrimaryKey: true,
				AutoID:     true,
			},
			{
				Name:     "embedding",
				DataType: entity.FieldTypeFloatVector,
				TypeParams: map[string]string{
					"dim": fmt.Sprintf("%d", mc.dimension),
				},
			},
			{
				Name:     "file_path",
				DataType: entity.FieldTypeVarChar,
				TypeParams: map[string]string{
					"max_length": "512",
				},
			},
			{
				Name:     "class_name",
				DataType: entity.FieldTypeVarChar,
				TypeParams: map[string]string{
					"max_length": "256",
				},
			},
			{
				Name:     "method_name",
				DataType: entity.FieldTypeVarChar,
				TypeParams: map[string]string{
					"max_length": "256",
				},
			},
			{
				Name:     "code",
				DataType: entity.FieldTypeVarChar,
				TypeParams: map[string]string{
					"max_length": "8192",
				},
			},
			{
				Name:     "language",
				DataType: entity.FieldTypeVarChar,
				TypeParams: map[string]string{
					"max_length": "32",
				},
			},
			{
				Name:     "start_line",
				DataType: entity.FieldTypeInt64,
			},
			{
				Name:     "end_line",
				DataType: entity.FieldTypeInt64,
			},
		},
	}

	if err := mc.Client.CreateCollection(ctx, schema, 1); err != nil {
		return fmt.Errorf("failed to create collection %s: %w", mc.collectionName, err)
	}

	// Build IVF_FLAT index on the embedding field for cosine similarity
	idx, err := entity.NewIndexIvfFlat(entity.L2, 128)
	if err != nil {
		return fmt.Errorf("failed to create index config: %w", err)
	}
	if err := mc.Client.CreateIndex(ctx, mc.collectionName, "embedding", idx, false); err != nil {
		return fmt.Errorf("failed to create index on embedding field: %w", err)
	}

	// Load collection to memory for search
	if err := mc.Client.LoadCollection(ctx, mc.collectionName, false); err != nil {
		return fmt.Errorf("failed to load collection %s: %w", mc.collectionName, err)
	}

	return nil
}

// Insert inserts code chunks with their embeddings into the collection.
func (mc *MilvusClient) Insert(ctx context.Context, filePaths, classNames, methodNames, codes, languages []string, startLines, endLines []int64, embeddings []entity.Vector) (int64, error) {
	n := len(filePaths)
	if n == 0 {
		return 0, nil
	}

	// Build columns
	colFilePath := entity.NewColumnVarChar("file_path", filePaths)
	colClassName := entity.NewColumnVarChar("class_name", classNames)
	colMethodName := entity.NewColumnVarChar("method_name", methodNames)
	colCode := entity.NewColumnVarChar("code", codes)
	colLanguage := entity.NewColumnVarChar("language", languages)
	colStartLine := entity.NewColumnInt64("start_line", startLines)
	colEndLine := entity.NewColumnInt64("end_line", endLines)

	// The embedding column — we expect FloatVector type
	floatEmbeddings, ok := embeddings[0].(entity.FloatVector)
	if !ok && len(embeddings) > 0 {
		// Try to use the first element to determine type; build a column from all vectors
		flatVectors := make([][]float32, len(embeddings))
		for i, v := range embeddings {
			switch vt := v.(type) {
			case entity.FloatVector:
				flatVectors[i] = vt
			default:
				return 0, fmt.Errorf("unsupported vector type at index %d", i)
			}
		}
		colEmbedding := entity.NewColumnFloatVector("embedding", mc.dimension, flatVectors)
		resp, err := mc.Client.Insert(ctx, mc.collectionName, "", colFilePath, colClassName, colMethodName, colCode, colLanguage, colStartLine, colEndLine, colEmbedding)
		if err != nil {
			return 0, fmt.Errorf("failed to insert into Milvus: %w", err)
		}
		return resp.IDCount, nil
	}

	flatVectors := make([][]float32, len(embeddings))
	for i, v := range embeddings {
		fv, ok := v.(entity.FloatVector)
		if !ok {
			return 0, fmt.Errorf("expected FloatVector at index %d", i)
		}
		flatVectors[i] = fv
	}
	colEmbedding := entity.NewColumnFloatVector("embedding", mc.dimension, flatVectors)

	resp, err := mc.Client.Insert(ctx, mc.collectionName, "", colFilePath, colClassName, colMethodName, colCode, colLanguage, colStartLine, colEndLine, colEmbedding)
	if err != nil {
		return 0, fmt.Errorf("failed to insert into Milvus: %w", err)
	}
	return resp.IDCount, nil
}

// Search performs a vector similarity search (cosine distance via L2 on normalized vectors)
// and returns the most similar code chunks.
func (mc *MilvusClient) Search(ctx context.Context, queryVector entity.Vector, topK int) ([]CodeChunk, error) {
	// Use L2 distance; for best cosine-similarity results, vectors should be normalized.
	sp, err := client.NewSearchParam(
		ctx,
		mc.collectionName,
		"embedding",
		[]entity.Vector{queryVector},
		[]string{"file_path", "class_name", "method_name", "code", "language", "start_line", "end_line"},
		topK,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create search param: %w", err)
	}

	results, err := mc.Client.Search(ctx, mc.collectionName, nil, "", []string{"file_path", "class_name", "method_name", "code", "language", "start_line", "end_line"}, sp)
	if err != nil {
		return nil, fmt.Errorf("Milvus search failed: %w", err)
	}
	if len(results) == 0 {
		return nil, nil
	}

	// Process results
	chunks := make([]CodeChunk, 0, topK)
	for _, result := range results {
		for i := 0; i < result.ResultCount; i++ {
			chunk := CodeChunk{
				Score: float64(1 - result.Scores[i]), // Convert L2 distance to cosine similarity approx
			}

			// Extract scalar fields
			for _, field := range result.Fields {
				switch col := field.(type) {
				case *entity.ColumnVarChar:
					vals, err := col.GetAsStringData()
					if err != nil {
						continue
					}
					if i < len(vals) {
						switch col.Name() {
						case "file_path":
							chunk.FilePath = vals[i]
						case "class_name":
							chunk.TypeName = vals[i]
						case "method_name":
							chunk.MethodName = vals[i]
						case "code":
							chunk.Code = vals[i]
						case "language":
							chunk.Language = vals[i]
						}
					}
				case *entity.ColumnInt64:
					vals, err := col.GetAsInt64Data()
					if err != nil {
						continue
					}
					if i < len(vals) {
						switch col.Name() {
						case "start_line":
							chunk.StartLine = int(vals[i])
						case "end_line":
							chunk.EndLine = int(vals[i])
						case "id":
							chunk.ID = vals[i]
						}
					}
				}
			}

			chunks = append(chunks, chunk)
		}
	}

	return chunks, nil
}

// DropCollection drops the collection from Milvus.
func (mc *MilvusClient) DropCollection(ctx context.Context) error {
	exists, err := mc.Client.HasCollection(ctx, mc.collectionName)
	if err != nil {
		return fmt.Errorf("failed to check collection existence: %w", err)
	}
	if !exists {
		return nil
	}
	if err := mc.Client.DropCollection(ctx, mc.collectionName); err != nil {
		return fmt.Errorf("failed to drop collection %s: %w", mc.collectionName, err)
	}
	return nil
}

// Close disconnects from the Milvus cluster.
func (mc *MilvusClient) Close() {
	mc.Client.Close()
}

// NormalizeVector normalizes a float64 vector to unit length (for cosine similarity).
func NormalizeVector(vec []float64) []float32 {
	norm := float64(0)
	for _, v := range vec {
		norm += v * v
	}
	if norm == 0 {
		normVec := make([]float32, len(vec))
		return normVec
	}
	norm = 1.0 / sqrtFloat64(norm)
	normalized := make([]float32, len(vec))
	for i, v := range vec {
		normalized[i] = float32(float64(v) * norm)
	}
	return normalized
}

func sqrtFloat64(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x / 2.0
	for i := 0; i < 10; i++ {
		z -= (z*z - x) / (2 * z)
	}
	return z
}

// Ensure compile-time check for entity.Vector interface.
var _ entity.Vector = entity.FloatVector{}

// GetUniqueID returns the timestamp-based unique ID for an insert operation.
func uniqueInsertID() int64 {
	return time.Now().UnixNano()
}
