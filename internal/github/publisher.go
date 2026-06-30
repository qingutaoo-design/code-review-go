package github

import (
	"context"
	"fmt"
	"os"
	"strings"

	"codemate-review/internal/model"

	"github.com/google/go-github/v68/github"
)

// CommentPublisher posts inline review comments and updates commit statuses on GitHub.
// All comments are formatted in Markdown with emoji, severity badges, suggestions, and confidence.
type CommentPublisher struct {
	client *github.Client
}

// NewCommentPublisher creates a new publisher using the GitHub client.
func NewCommentPublisher(client *github.Client) *CommentPublisher {
	return &CommentPublisher{client: client}
}

// severityEmoji maps severity levels to emoji for markdown formatting.
func severityEmoji(s model.Severity) string {
	switch s {
	case model.SeverityCritical:
		return "🔴"
	case model.SeverityHigh:
		return "🟠"
	case model.SeverityMedium:
		return "🟡"
	case model.SeverityLow:
		return "🟢"
	default:
		return "⚪"
	}
}

// severityBadge returns a formatted severity badge string.
func severityBadge(s model.Severity) string {
	switch s {
	case model.SeverityCritical:
		return "![CRITICAL](https://img.shields.io/badge/CRITICAL-red)"
	case model.SeverityHigh:
		return "![HIGH](https://img.shields.io/badge/HIGH-orange)"
	case model.SeverityMedium:
		return "![MEDIUM](https://img.shields.io/badge/MEDIUM-yellow)"
	case model.SeverityLow:
		return "![LOW](https://img.shields.io/badge/LOW-green)"
	default:
		return "![INFO](https://img.shields.io/badge/INFO-gray)"
	}
}

// categoryEmoji maps review categories to emoji.
func categoryEmoji(c model.ReviewCategory) string {
	switch c {
	case model.CategoryBug:
		return "🐛"
	case model.CategorySecurity:
		return "🔒"
	case model.CategoryPerformance:
		return "⚡"
	case model.CategoryStyle:
		return "🎨"
	case model.CategoryDesign:
		return "🏗️"
	default:
		return "💡"
	}
}

// formatComment formats a single ReviewComment into a Markdown string.
func formatComment(c model.ReviewComment) string {
	var b strings.Builder

	// Title line with emoji, severity badge, and category
	b.WriteString(fmt.Sprintf("%s %s **%s**\n\n", severityEmoji(c.Severity), categoryEmoji(c.Category), c.Title))

	// Severity and confidence info
	b.WriteString(fmt.Sprintf("> %s | Confidence: %d/100 | Category: %s\n\n",
		severityBadge(c.Severity), c.Confidence, c.Category))

	// Description
	if c.Description != "" {
		b.WriteString(c.Description)
		b.WriteString("\n\n")
	}

	// Suggestion
	if c.Suggestion != "" {
		b.WriteString("**💡 Suggestion:**\n")
		b.WriteString(c.Suggestion)
		b.WriteString("\n\n")
	}

	// Suggested code
	if c.SuggestedCode != "" {
		b.WriteString("**📝 Suggested Code:**\n")
		b.WriteString("```suggestion\n")
		b.WriteString(c.SuggestedCode)
		b.WriteString("\n```\n")
	}

	// References
	if len(c.References) > 0 {
		b.WriteString("\n**📚 References:**\n")
		for _, ref := range c.References {
			b.WriteString(fmt.Sprintf("- %s\n", ref))
		}
	}

	// Agent attribution
	b.WriteString(fmt.Sprintf("\n---\n*Reviewed by %s*\n", c.AgentName))

	return b.String()
}

// PublishComment posts a single inline review comment on the PR diff.
func (cp *CommentPublisher) PublishComment(ctx context.Context, owner, repo string, prNumber int, commitSHA string, c model.ReviewComment) (int64, error) {
	body := formatComment(c)

	comment := &github.PullRequestComment{
		Body:     github.String(body),
		Path:     github.String(c.FilePath),
		Position: github.Int(c.Line),
		CommitID: github.String(commitSHA),
	}

	created, _, err := cp.client.PullRequests.CreateComment(ctx, owner, repo, prNumber, comment)
	if err != nil {
		return 0, fmt.Errorf("failed to create comment on %s:%d: %w", c.FilePath, c.Line, err)
	}

	return created.GetID(), nil
}

// PublishComments posts multiple inline review comments on the PR diff.
// Returns a map of comment index -> GitHub comment ID for tracking.
func (cp *CommentPublisher) PublishComments(ctx context.Context, owner, repo string, prNumber int, commitSHA string, comments []model.ReviewComment) (map[int]int64, error) {
	ids := make(map[int]int64, len(comments))

	for i, c := range comments {
		id, err := cp.PublishComment(ctx, owner, repo, prNumber, commitSHA, c)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to publish comment %d (%s:%d): %v\n", i, c.FilePath, c.Line, err)
			continue
		}
		ids[i] = id
	}

	return ids, nil
}

// CommitStatusState maps the review overall score to a GitHub commit status state.
func commitStatusState(score int) string {
	switch {
	case score >= 90:
		return "success"
	case score >= 70:
		return "neutral"
	default:
		return "failure"
	}
}

// UpdateCommitStatus sets the commit status for the reviewed SHA.
// The status reflects the overall review score.
func (cp *CommentPublisher) UpdateCommitStatus(ctx context.Context, owner, repo, commitSHA string, result model.ReviewResult) error {
	state := commitStatusState(result.OverallScore)

	description := fmt.Sprintf("CodeMate score: %d/100 (%d critical, %d high, %d medium, %d low)",
		result.OverallScore,
		result.CriticalCount,
		result.HighCount,
		result.MediumCount,
		result.LowCount,
	)

	status := &github.RepoStatus{
		State:       github.String(state),
		Description: github.String(description),
		Context:     github.String("codemate-review"),
	}

	_, _, err := cp.client.Repositories.CreateStatus(ctx, owner, repo, commitSHA, status)
	if err != nil {
		return fmt.Errorf("failed to update commit status for %s: %w", commitSHA, err)
	}

	return nil
}

// PublishSummaryComment posts a summary comment on the PR with overall statistics.
func (cp *CommentPublisher) PublishSummaryComment(ctx context.Context, owner, repo string, prNumber int, result model.ReviewResult) (int64, error) {
	var b strings.Builder

	b.WriteString("## 📋 CodeMate Review Summary\n\n")
	b.WriteString(fmt.Sprintf("**Overall Score:** %d/100\n\n", result.OverallScore))

	// Severity breakdown
	b.WriteString("| Severity | Count |\n")
	b.WriteString("|----------|------:|\n")
	b.WriteString(fmt.Sprintf("| 🔴 Critical | %d |\n", result.CriticalCount))
	b.WriteString(fmt.Sprintf("| 🟠 High | %d |\n", result.HighCount))
	b.WriteString(fmt.Sprintf("| 🟡 Medium | %d |\n", result.MediumCount))
	b.WriteString(fmt.Sprintf("| 🟢 Low | %d |\n", result.LowCount))
	b.WriteString(fmt.Sprintf("| **Total** | **%d** |\n", len(result.Comments)))
	b.WriteString("\n")

	// Token usage and duration
	b.WriteString(fmt.Sprintf("> ⚙️ LLM tokens used: %d | Duration: %d ms\n\n", result.LLMTokensUsed, result.DurationMs))

	// List comments
	if len(result.Comments) > 0 {
		b.WriteString("### Issues Found\n\n")
		for i, c := range result.Comments {
			b.WriteString(fmt.Sprintf("%d. %s **%s** — %s:%d (%s)\n",
				i+1,
				severityEmoji(c.Severity),
				c.Title,
				c.FilePath,
				c.Line,
				c.Category,
			))
		}
	}

	comment := &github.IssueComment{
		Body: github.String(b.String()),
	}

	created, _, err := cp.client.Issues.CreateComment(ctx, owner, repo, prNumber, comment)
	if err != nil {
		return 0, fmt.Errorf("failed to create summary comment: %w", err)
	}

	return created.GetID(), nil
}
