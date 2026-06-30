package model

// ReviewJob 队列中的审查任务
type ReviewJob struct {
	RepoFullName   string `json:"repoFullName"`
	PRNumber       int    `json:"prNumber"`
	HeadSha        string `json:"headSha"`
	InstallationID int64  `json:"installationId"`
}

// ChangedFile PR 中变更的文件
type ChangedFile struct {
	Path       string     `json:"path"`
	ChangeType ChangeType `json:"changeType"`
	Additions  int        `json:"additions"`
	Deletions  int        `json:"deletions"`
}

// ChangedMethod 变更的方法——审查的最小单元
type ChangedMethod struct {
	FilePath     string     `json:"filePath"`
	TypeName     string     `json:"typeName"`
	MethodName   string     `json:"methodName"`
	FullCode     string     `json:"fullCode"`
	DiffCode     string     `json:"diffCode"`
	ChangeType   ChangeType `json:"changeType"`
	Callers      []string   `json:"callers,omitempty"`
	Callees      []string   `json:"callees,omitempty"`
	Dependencies []string   `json:"dependencies,omitempty"`
	StartLine    int        `json:"startLine"`
	EndLine      int        `json:"endLine"`
}

// ProjectInfo 项目元信息
type ProjectInfo struct {
	BuildTool      string   `json:"buildTool"`
	Frameworks     []string `json:"frameworks"`
	Language       string   `json:"language"`
	LanguageVer    string   `json:"languageVersion"`
	SizeLoc        int      `json:"sizeLoc"`
}

// PRInfo PR 基本信息
type PRInfo struct {
	Title   string
	Body    string
	BaseSha string
	HeadSha string
}

// PRContext 审查上下文——传递给 agent
type PRContext struct {
	RepoName        string         `json:"repoName"`
	PRNumber        int            `json:"prNumber"`
	PRTitle         string         `json:"prTitle"`
	PRDescription   string         `json:"prDescription"`
	BaseSha         string         `json:"baseSha"`
	HeadSha         string         `json:"headSha"`
	ProjectInfo     ProjectInfo    `json:"projectInfo"`
	ChangedFiles    []ChangedFile  `json:"changedFiles"`
	ChangedMethods  []ChangedMethod `json:"changedMethods"`
	RepoID          int64          `json:"repoId"`
	Config          CodemateConfig `json:"config"`
}

// ReviewComment 审查评论——每条对应一个发现的问题
type ReviewComment struct {
	AgentName      string         `json:"agentName"`
	FilePath       string         `json:"filePath"`
	Line           int            `json:"line"`
	Severity       Severity       `json:"severity"`
	Category       ReviewCategory `json:"category"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Suggestion     string         `json:"suggestion"`
	SuggestedCode  string         `json:"suggestedCode,omitempty"`
	Confidence     int            `json:"confidence"`
	References     []string       `json:"references,omitempty"`
}

// ReviewResult 审查结果
type ReviewResult struct {
	HeadSha         string           `json:"headSha"`
	Comments        []ReviewComment  `json:"comments"`
	OverallScore    int              `json:"overallScore"`
	CriticalCount   int              `json:"criticalCount"`
	HighCount       int              `json:"highCount"`
	MediumCount     int              `json:"mediumCount"`
	LowCount        int              `json:"lowCount"`
	LLMTokensUsed   int              `json:"llmTokensUsed"`
	DurationMs      int64            `json:"durationMs"`
}

// NewReviewResult 从评论列表构建 ReviewResult
func NewReviewResult(headSha string, comments []ReviewComment, tokensUsed int, durationMs int64) ReviewResult {
	var critical, high, medium, low int
	for _, c := range comments {
		switch c.Severity {
		case SeverityCritical:
			critical++
		case SeverityHigh:
			high++
		case SeverityMedium:
			medium++
		case SeverityLow:
			low++
		}
	}
	score := 100 - critical*20 - high*10 - medium*5 - low
	if score < 0 {
		score = 0
	}
	return ReviewResult{
		HeadSha:       headSha,
		Comments:      comments,
		OverallScore:  score,
		CriticalCount: critical,
		HighCount:     high,
		MediumCount:   medium,
		LowCount:      low,
		LLMTokensUsed: tokensUsed,
		DurationMs:    durationMs,
	}
}

// CodemateConfig 仓库级配置文件 (.codemate.yml)
type CodemateConfig struct {
	Version       int                  `yaml:"version"`
	Agents        AgentConfig          `yaml:"agents"`
	MinSeverity   Severity             `yaml:"minSeverity"`
	MaxComments   int                  `yaml:"maxCommentsPerPr"`
	MinConfidence int                  `yaml:"minConfidence"`
	Exclude       []string             `yaml:"exclude"`
	CustomRules   []string             `yaml:"customRules"`
	LLM           LLMConfig            `yaml:"llm"`
}

// AgentConfig 各 agent 启用开关
type AgentConfig struct {
	Bug         bool `yaml:"bug"`
	Security    bool `yaml:"security"`
	Performance bool `yaml:"performance"`
	Style       bool `yaml:"style"`
	Design      bool `yaml:"design"`
}

// LLMConfig LLM 配置
type LLMConfig struct {
	Provider        string `yaml:"provider"`
	Model           string `yaml:"model"`
	MaxTokensReview int    `yaml:"maxTokensPerReview"`
}

// DefaultCodemateConfig 返回默认配置
func DefaultCodemateConfig() CodemateConfig {
	return CodemateConfig{
		Version: 1,
		Agents: AgentConfig{
			Bug:         true,
			Security:    true,
			Performance: true,
			Style:       true,
			Design:      true,
		},
		MinSeverity:   SeverityLow,
		MaxComments:   20,
		MinConfidence: 60,
		Exclude:       []string{},
		CustomRules:   []string{},
		LLM: LLMConfig{
			Provider:        "deepseek",
			Model:           "deepseek-chat",
			MaxTokensReview: 50000,
		},
	}
}

// IsAgentEnabled 判断 agent 是否启用
func (c CodemateConfig) IsAgentEnabled(name string) bool {
	switch name {
	case "bug":
		return c.Agents.Bug
	case "security":
		return c.Agents.Security
	case "performance":
		return c.Agents.Performance
	case "style":
		return c.Agents.Style
	case "design":
		return c.Agents.Design
	default:
		return false
	}
}
