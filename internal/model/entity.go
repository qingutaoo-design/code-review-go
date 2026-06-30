package model

import "time"

// RepositoryEntity 仓库持久化记录
type RepositoryEntity struct {
	ID             int64      `gorm:"column:id;primaryKey;autoIncrement"`
	GithubID       int64      `gorm:"column:github_id;uniqueIndex"`
	FullName       string     `gorm:"column:full_name;uniqueIndex"`
	InstallationID int64      `gorm:"column:installation_id"`
	Config         string     `gorm:"column:config;type:json"` // JSON 序列化的 CodemateConfig
	CreatedAt      time.Time  `gorm:"column:created_at"`
	IndexedAt      *time.Time `gorm:"column:indexed_at"`
}

func (RepositoryEntity) TableName() string { return "repositories" }

// ReviewEntity 审查记录
type ReviewEntity struct {
	ID           int64           `gorm:"column:id;primaryKey;autoIncrement"`
	RepoID       int64           `gorm:"column:repo_id;index"`
	PRNumber     int             `gorm:"column:pr_number"`
	CommitSha    string          `gorm:"column:commit_sha"`
	Status       ReviewJobStatus `gorm:"column:status"`
	OverallScore int             `gorm:"column:overall_score"`
	CriticalCnt  int             `gorm:"column:critical_count"`
	HighCnt      int             `gorm:"column:high_count"`
	MediumCnt    int             `gorm:"column:medium_count"`
	LowCnt       int             `gorm:"column:low_count"`
	TokensUsed   int             `gorm:"column:llm_tokens_used"`
	CostUSD      float64         `gorm:"column:llm_cost_usd"`
	DurationMs   int64           `gorm:"column:duration_ms"`
	ErrorMsg     string          `gorm:"column:error_message"`
	ErrorStage   string          `gorm:"column:error_stage"`
	CreatedAt    time.Time       `gorm:"column:created_at"`
	FinishedAt   *time.Time      `gorm:"column:finished_at"`
}

func (ReviewEntity) TableName() string { return "reviews" }

// ReviewCommentEntity 审查评论持久化
type ReviewCommentEntity struct {
	ID              int64          `gorm:"column:id;primaryKey;autoIncrement"`
	ReviewID        int64          `gorm:"column:review_id;index"`
	AgentName       string         `gorm:"column:agent_name"`
	Severity        Severity       `gorm:"column:severity"`
	Category        ReviewCategory `gorm:"column:category"`
	FilePath        string         `gorm:"column:file_path"`
	Line            int            `gorm:"column:line"`
	Title           string         `gorm:"column:title"`
	Description     string         `gorm:"column:description"`
	Suggestion      string         `gorm:"column:suggestion"`
	SuggestedCode   string         `gorm:"column:suggested_code"`
	Confidence      int            `gorm:"column:confidence"`
	GithubCommentID int64          `gorm:"column:github_comment_id"`
	CreatedAt       time.Time      `gorm:"column:created_at"`
}

func (ReviewCommentEntity) TableName() string { return "review_comments" }
