package service

import (
	"context"
	"log"
	"sync"
	"time"

	"codemate-review/internal/model"
	"codemate-review/internal/rag"
)

// IndexingService 代码索引服务——惰性索引仓库代码到 Milvus
type IndexingService struct {
	codeIndexer *rag.CodeIndexer
	mu          sync.Mutex
	indexed     map[int64]string // repoID -> headSha (已索引的版本)
}

func NewIndexingService(codeIndexer *rag.CodeIndexer) *IndexingService {
	return &IndexingService{
		codeIndexer: codeIndexer,
		indexed:     make(map[int64]string),
	}
}

// EnsureIndexed 确保仓库已被索引（惰性：仅首次审查时索引）
func (s *IndexingService) EnsureIndexed(ctx context.Context, repoEntity *model.RepositoryEntity, headSha string, files map[string]string) error {
	s.mu.Lock()
	existingSha, indexed := s.indexed[repoEntity.ID]
	s.mu.Unlock()

	if indexed && existingSha == headSha {
		return nil // 已经是最新版本
	}

	if s.codeIndexer == nil {
		return nil // 没有索引器
	}

	log.Printf("[index] indexing repo=%s id=%d sha=%s", repoEntity.FullName, repoEntity.ID, headSha)

	// 构建代码块列表
	var chunks []rag.IndexableChunk
	for filePath, content := range files {
		// 简化：每个文件作为一个 chunk
		chunks = append(chunks, rag.IndexableChunk{
			FilePath:  filePath,
			Code:      content,
			Language:  "auto",
			StartLine: 1,
			EndLine:   1,
		})
	}

	if len(chunks) == 0 {
		return nil
	}

	startTime := time.Now()

	// 索引到 Milvus
	if _, err := s.codeIndexer.IndexChunks(ctx, chunks); err != nil {
		return err
	}

	s.mu.Lock()
	s.indexed[repoEntity.ID] = headSha
	s.mu.Unlock()

	log.Printf("[index] indexed %d chunks for repo=%s in %v", len(chunks), repoEntity.FullName, time.Since(startTime))
	return nil
}

// IsIndexed 检查仓库是否已被索引到指定版本
func (s *IndexingService) IsIndexed(repoID int64, headSha string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sha, ok := s.indexed[repoID]
	return ok && sha == headSha
}
