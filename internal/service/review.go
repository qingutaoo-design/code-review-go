package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"codemate-review/internal/github"
	"codemate-review/internal/model"
	"codemate-review/internal/parser"
	"codemate-review/internal/repository"

	ghlib "github.com/google/go-github/v68/github"
	"github.com/redis/go-redis/v9"
	"gopkg.in/yaml.v3"
)

// ReviewService 审查服务——主编排器
type ReviewService struct {
	ghClient      *github.GitHubClient
	diffParser    *parser.PRDiffParser
	methodExtractor *parser.MethodExtractor
	projectDetector *parser.ProjectInfoDetector
	orchestrator  Orchestrator
	aggregator    *ResultAggregator
	publisher     *github.CommentPublisher
	repoRepo      *repository.RepositoryRepo
	reviewRepo    *repository.ReviewRepo
	commentRepo   *repository.CommentRepo
	rdb           *redis.Client
	indexSvc      *IndexingService
	enableRAG     bool
}

// Orchestrator 审查编排器接口（解耦 agent 模块）
type Orchestrator interface {
	Orchestrate(ctx context.Context, prCtx model.PRContext) OrchestrateResult
}

// OrchestrateResult 编排结果
type OrchestrateResult struct {
	Comments   []model.ReviewComment
	TokensUsed int
	DurationMs int64
	Err        error
}

// ResultAggregator 聚合器接口
type ResultAggregator interface {
	Aggregate(headSha string, comments []model.ReviewComment, tokensUsed int, durationMs int64) model.ReviewResult
}

func NewReviewService(
	ghClient *github.GitHubClient,
	diffParser *parser.PRDiffParser,
	methodExtractor *parser.MethodExtractor,
	projectDetector *parser.ProjectInfoDetector,
	orchestrator Orchestrator,
	aggregator ResultAggregator,
	publisher *github.CommentPublisher,
	repoRepo *repository.RepositoryRepo,
	reviewRepo *repository.ReviewRepo,
	commentRepo *repository.CommentRepo,
	rdb *redis.Client,
	indexSvc *IndexingService,
	enableRAG bool,
) *ReviewService {
	return &ReviewService{
		ghClient:        ghClient,
		diffParser:      diffParser,
		methodExtractor: methodExtractor,
		projectDetector: projectDetector,
		orchestrator:    orchestrator,
		aggregator:      aggregator,
		publisher:       publisher,
		repoRepo:        repoRepo,
		reviewRepo:      reviewRepo,
		commentRepo:     commentRepo,
		rdb:             rdb,
		indexSvc:        indexSvc,
		enableRAG:       enableRAG,
	}
}

// RunReview 执行完整的审查流程
// 返回 error，但内部异常已经过 stage 追踪
func (s *ReviewService) RunReview(ctx context.Context, job *model.ReviewJob) (err error) {
	var stage string
	defer func() {
		if err != nil {
			log.Printf("[review] FAILED at stage=%q repo=%s pr=%d: %v", stage, job.RepoFullName, job.PRNumber, err)
		}
	}()

	// === 1. 解析仓库全名 ===
	stage = "parse-repo"
	owner, repo, err := parseRepoFullName(job.RepoFullName)
	if err != nil {
		return fmt.Errorf("parse repo name: %w", err)
	}

	// === 2. 查找或创建仓库记录 ===
	stage = "find-repo"
	repoEntity, _, err := s.repoRepo.FindOrCreate(job.RepoFullName, 0, job.InstallationID)
	if err != nil {
		return fmt.Errorf("find/create repo: %w", err)
	}

	// === 3. 创建审查记录 ===
	stage = "create-review"
	reviewEntity := &model.ReviewEntity{
		RepoID:    repoEntity.ID,
		PRNumber:  job.PRNumber,
		CommitSha: job.HeadSha,
		Status:    model.JobStatusRunning,
		CreatedAt: time.Now(),
	}
	if err := s.reviewRepo.Create(reviewEntity); err != nil {
		return fmt.Errorf("create review record: %w", err)
	}

	reviewID := reviewEntity.ID

	// === 4. 获取 PR 信息 ===
	stage = "fetch-pr"
	ghPR, err := s.ghClient.FetchPR(ctx, owner, repo, job.PRNumber)
	if err != nil {
		s.reviewRepo.UpdateError(reviewID, stage, err.Error())
		return fmt.Errorf("fetch PR info: %w", err)
	}

	// 将 github.PullRequest 转换为 PRInfo
	prInfo := ghPRToInfo(ghPR)

	// === 5. 加载仓库配置 (.codemate.yml) ===
	stage = "load-config"
	cfg := s.loadRepoConfig(ctx, owner, repo, job.HeadSha)

	// === 6. 获取 Diff ===
	stage = "fetch-diff"
	diffRaw, err := s.ghClient.FetchDiff(ctx, owner, repo, job.PRNumber)
	if err != nil {
		s.reviewRepo.UpdateError(reviewID, stage, err.Error())
		return fmt.Errorf("fetch diff: %w", err)
	}

	// === 7. 解析 Diff → Hunks → 过滤 ===
	stage = "parse-diff"
	hunks := s.diffParser.Parse(diffRaw)

	// 应用排除过滤
	hunks = s.filterExcluded(hunks, cfg.Exclude)
	if len(hunks) == 0 {
		// 没有需要审查的变更
		log.Printf("[review] repo=%s pr=%d: no hunks after exclusion filter, skipping", job.RepoFullName, job.PRNumber)
		s.reviewRepo.UpdateStatus(reviewID, model.JobStatusSuccess, 100, 0, 0, 0, 0, 0, 0, 0, "", "")
		return nil
	}

	// === 8. 获取变更文件内容 ===
	stage = "fetch-files"
	filePaths := extractFilePaths(hunks)
	files, err := s.ghClient.FetchFiles(ctx, owner, repo, filePaths, job.HeadSha)
	if err != nil {
		s.reviewRepo.UpdateError(reviewID, stage, err.Error())
		return fmt.Errorf("fetch files: %w", err)
	}

	// 过滤过大的文件
	files = filterLargeFiles(files, 1000)

	// === 9. 提取变更方法 ===
	stage = "extract-methods"
	methods := s.methodExtractor.Extract(hunks, files)

	if len(methods) == 0 {
		// 没有可提取的方法
		log.Printf("[review] repo=%s pr=%d: no methods extracted, skipping", job.RepoFullName, job.PRNumber)
		s.reviewRepo.UpdateStatus(reviewID, model.JobStatusSuccess, 100, 0, 0, 0, 0, 0, 0, 0, "", "")
		return nil
	}

	// === 10. 检测项目信息 ===
	stage = "project-info"
	projectInfo := s.detectProjectInfo(ctx, owner, repo, job.HeadSha)

	// === 11. (可选) RAG 索引 ===
	if s.enableRAG && s.indexSvc != nil {
		stage = "rag-index"
		if err := s.indexSvc.EnsureIndexed(ctx, repoEntity, job.HeadSha, files); err != nil {
			log.Printf("[review] rag indexing warning: %v", err)
			// 不阻断流程
		}
	}

	// === 12. 构建 PR 上下文 ===
	stage = "build-context"
	prCtx := model.PRContext{
		RepoName:       job.RepoFullName,
		PRNumber:       job.PRNumber,
		PRTitle:        prInfo.Title,
		PRDescription:  prInfo.Body,
		BaseSha:        prInfo.BaseSha,
		HeadSha:        job.HeadSha,
		ProjectInfo:    projectInfo,
		ChangedFiles:   extractChangedFiles(hunks),
		ChangedMethods: methods,
		RepoID:         repoEntity.ID,
		Config:         cfg,
	}

	// === 13. 代理审查 ===
	stage = "agent-review"
	startTime := time.Now()
	result := s.orchestrator.Orchestrate(ctx, prCtx)
	durationMs := time.Since(startTime).Milliseconds()

	if result.Err != nil {
		s.reviewRepo.UpdateError(reviewID, stage, result.Err.Error())
		return fmt.Errorf("orchestrate review: %w", result.Err)
	}

	// === 14. 聚合结果 ===
	stage = "aggregate"
	reviewResult := s.aggregator.Aggregate(job.HeadSha, result.Comments, result.TokensUsed, durationMs)

	// === 15. 发布到 GitHub ===
	stage = "publish"
	if len(reviewResult.Comments) > 0 {
		if err := s.publisher.PublishComments(ctx, owner, repo, job.PRNumber, job.HeadSha, reviewResult.Comments); err != nil {
			log.Printf("[review] publish comments warning: %v", err)
		}
		// 更新 commit status
		if err := s.publisher.UpdateCommitStatus(ctx, owner, repo, job.HeadSha, reviewResult); err != nil {
			log.Printf("[review] update status warning: %v", err)
		}
	}

	// === 16. 持久化结果 ===
	stage = "persist"
	var commentEntities []model.ReviewCommentEntity
	for _, c := range reviewResult.Comments {
		commentEntities = append(commentEntities, model.ReviewCommentEntity{
			ReviewID:    reviewID,
			AgentName:   c.AgentName,
			Severity:    c.Severity,
			Category:    c.Category,
			FilePath:    c.FilePath,
			Line:        c.Line,
			Title:       c.Title,
			Description: c.Description,
			Suggestion:  c.Suggestion,
			Confidence:  c.Confidence,
		})
	}
	if len(commentEntities) > 0 {
		_ = s.commentRepo.BatchCreate(commentEntities)
	}

	// 估算成本（简化：$0.002/1K tokens for DeepSeek）
	costUSD := float64(result.TokensUsed) * 0.002 / 1000.0

	// 更新审查状态
	stage = "update-status"
	if err := s.reviewRepo.UpdateStatus(
		reviewID, model.JobStatusSuccess,
		reviewResult.OverallScore,
		reviewResult.CriticalCount, reviewResult.HighCount,
		reviewResult.MediumCount, reviewResult.LowCount,
		result.TokensUsed, costUSD, durationMs,
		"", "",
	); err != nil {
		return fmt.Errorf("update review status: %w", err)
	}

	log.Printf("[review] SUCCESS repo=%s pr=%d comments=%d score=%d tokens=%d duration=%dms",
		job.RepoFullName, job.PRNumber, len(reviewResult.Comments),
		reviewResult.OverallScore, result.TokensUsed, durationMs)

	return nil
}

// loadRepoConfig 从 GitHub 加载仓库配置文件
func (s *ReviewService) loadRepoConfig(ctx context.Context, owner, repo, ref string) model.CodemateConfig {
	cfg := model.DefaultCodemateConfig()

	content, err := s.ghClient.FetchFile(ctx, owner, repo, ".codemate.yml", ref)
	if err != nil {
		// 没有配置文件，使用默认值
		return cfg
	}

	var fileCfg model.CodemateConfig
	if err := yaml.Unmarshal([]byte(content), &fileCfg); err != nil {
		log.Printf("[review] parse .codemate.yml warning: %v, using defaults", err)
		return cfg
	}

	// 合并：仅覆盖非零值
	if fileCfg.Version > 0 {
		cfg.Version = fileCfg.Version
	}
	if fileCfg.MinSeverity > 0 {
		cfg.MinSeverity = fileCfg.MinSeverity
	}
	if fileCfg.MaxComments > 0 {
		cfg.MaxComments = fileCfg.MaxComments
	}
	if fileCfg.MinConfidence > 0 {
		cfg.MinConfidence = fileCfg.MinConfidence
	}
	if len(fileCfg.Exclude) > 0 {
		cfg.Exclude = fileCfg.Exclude
	}
	if len(fileCfg.CustomRules) > 0 {
		cfg.CustomRules = fileCfg.CustomRules
	}
	// Agents
	if fileCfg.Agents.Bug || fileCfg.Agents.Security || fileCfg.Agents.Performance ||
		fileCfg.Agents.Style || fileCfg.Agents.Design {
		cfg.Agents = fileCfg.Agents
	}
	// LLM
	if fileCfg.LLM.Provider != "" {
		cfg.LLM.Provider = fileCfg.LLM.Provider
	}
	if fileCfg.LLM.Model != "" {
		cfg.LLM.Model = fileCfg.LLM.Model
	}
	if fileCfg.LLM.MaxTokensReview > 0 {
		cfg.LLM.MaxTokensReview = fileCfg.LLM.MaxTokensReview
	}

	return cfg
}

// detectProjectInfo 检测项目信息
func (s *ReviewService) detectProjectInfo(ctx context.Context, owner, repo, ref string) model.ProjectInfo {
	// 获取项目根目录文件列表
	rootFiles, err := s.ghClient.ListRootFiles(ctx, owner, repo, ref)
	if err != nil {
		return model.ProjectInfo{BuildTool: "unknown", Language: "unknown"}
	}

	return s.projectDetector.DetectFromList(rootFiles)
}

// filterExcluded 应用排除过滤
func (s *ReviewService) filterExcluded(hunks []parser.DiffHunk, excludes []string) []parser.DiffHunk {
	if len(excludes) == 0 {
		return hunks
	}
	var filtered []parser.DiffHunk
	for _, h := range hunks {
		excluded := false
		for _, pattern := range excludes {
			if matchGlob(pattern, h.FilePath) {
				excluded = true
				break
			}
		}
		if !excluded {
			filtered = append(filtered, h)
		}
	}
	return filtered
}

// matchGlob 简易 glob 匹配（仅支持 * 通配符）
func matchGlob(pattern, path string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == path
	}
	idx := 0
	for i, part := range parts {
		if part == "" {
			continue
		}
		if i == 0 {
			if !strings.HasPrefix(path[idx:], part) {
				return false
			}
			idx += len(part)
		} else {
			n := strings.Index(path[idx:], part)
			if n < 0 {
				return false
			}
			idx += n + len(part)
		}
	}
	return true
}

// parseRepoFullName 解析 owner/repo
func parseRepoFullName(fullName string) (owner, repo string, err error) {
	parts := strings.SplitN(fullName, "/", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid repo full name: %s", fullName)
	}
	return parts[0], parts[1], nil
}

// extractFilePaths 从 hunk 中提取唯一切换文件路径列表
func extractFilePaths(hunks []parser.DiffHunk) []string {
	seen := make(map[string]bool)
	var paths []string
	for _, h := range hunks {
		if !seen[h.FilePath] {
			seen[h.FilePath] = true
			paths = append(paths, h.FilePath)
		}
	}
	return paths
}

// extractChangedFiles 从 hunk 构建 ChangedFile 列表
func extractChangedFiles(hunks []parser.DiffHunk) []model.ChangedFile {
	fileStats := make(map[string]*model.ChangedFile)
	for _, h := range hunks {
		if _, ok := fileStats[h.FilePath]; !ok {
			fileStats[h.FilePath] = &model.ChangedFile{
				Path:       h.FilePath,
				ChangeType: model.ChangeTypeModified,
				Additions:  len(h.AddedLines),
				Deletions:  len(h.RemovedLines),
			}
		} else {
			stat := fileStats[h.FilePath]
			stat.Additions += h.AddedLines
			stat.Deletions += h.RemovedLines
		}
	}
	var files []model.ChangedFile
	for _, f := range fileStats {
		files = append(files, *f)
	}
	return files
}

// filterLargeFiles 过滤超过行数限制的文件
func filterLargeFiles(files map[string]string, maxLines int) map[string]string {
	result := make(map[string]string, len(files))
	for path, content := range files {
		lines := strings.Count(content, "\n") + 1
		if lines <= maxLines {
			result[path] = content
		}
	}
	return result
}

// ghPRToInfo 将 go-github PullRequest 转换为 PRInfo
func ghPRToInfo(pr *ghlib.PullRequest) model.PRInfo {
	info := model.PRInfo{
		Title: pr.GetTitle(),
		Body:  pr.GetBody(),
	}
	if pr.Base != nil {
		info.BaseSha = pr.Base.GetSHA()
	}
	if pr.Head != nil {
		info.HeadSha = pr.Head.GetSHA()
	}
	return info
}

// Ensure ReviewService implements necessary interfaces
var _ interface{ RunReview(context.Context, *model.ReviewJob) error } = (*ReviewService)(nil)
