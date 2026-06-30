package model

// ChangeType 变更类型
type ChangeType string

const (
	ChangeTypeAdded    ChangeType = "ADDED"
	ChangeTypeModified ChangeType = "MODIFIED"
	ChangeTypeDeleted  ChangeType = "DELETED"
)

// ReviewCategory 审查类别
type ReviewCategory string

const (
	CategoryBug         ReviewCategory = "BUG"
	CategorySecurity    ReviewCategory = "SECURITY"
	CategoryPerformance ReviewCategory = "PERFORMANCE"
	CategoryStyle       ReviewCategory = "STYLE"
	CategoryDesign      ReviewCategory = "DESIGN"
)

// Severity 严重级别
type Severity int

const (
	SeverityLow      Severity = 1
	SeverityMedium   Severity = 2
	SeverityHigh     Severity = 3
	SeverityCritical Severity = 4
)

func (s Severity) Rank() int { return int(s) }

func (s Severity) AtLeast(other Severity) bool { return s >= other }

// ReviewJobStatus 审查任务状态
type ReviewJobStatus string

const (
	JobStatusPending   ReviewJobStatus = "pending"
	JobStatusRunning   ReviewJobStatus = "running"
	JobStatusSuccess   ReviewJobStatus = "success"
	JobStatusFailed    ReviewJobStatus = "failed"
	JobStatusCancelled ReviewJobStatus = "cancelled"
)
