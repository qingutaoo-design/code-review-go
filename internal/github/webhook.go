package github

import (
	"encoding/json"
	"fmt"

	"codemate-review/internal/model"
)

// WebhookPayloadParser parses GitHub PR webhook payloads and produces ReviewJob values.
type WebhookPayloadParser struct{}

// GitHubWebhookPayload represents the relevant subset of a GitHub PR webhook event.
type GitHubWebhookPayload struct {
	Action      string `json:"action"`
	Number      int    `json:"number"`
	Repository  *struct {
		FullName string `json:"full_name"`
		ID       int64  `json:"id"`
	} `json:"repository"`
	Installation *struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	PullRequest *struct {
		Head *struct {
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
}

// validActions lists the PR actions that trigger a review.
var validActions = map[string]bool{
	"opened":      true,
	"synchronize": true,
	"reopened":    true,
}

// NewWebhookPayloadParser creates a new parser.
func NewWebhookPayloadParser() *WebhookPayloadParser {
	return &WebhookPayloadParser{}
}

// Parse parses a raw JSON payload and returns a ReviewJob if the event is valid.
// Returns nil, nil if the action is not a review-triggering event.
func (p *WebhookPayloadParser) Parse(rawJSON []byte) (*model.ReviewJob, error) {
	var payload GitHubWebhookPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse webhook payload: %w", err)
	}

	// Validate required fields
	if payload.Repository == nil {
		return nil, fmt.Errorf("webhook payload missing repository field")
	}
	if payload.PullRequest == nil {
		return nil, fmt.Errorf("webhook payload missing pull_request field")
	}
	if payload.PullRequest.Head == nil {
		return nil, fmt.Errorf("webhook payload missing pull_request.head field")
	}

	// Validate action
	if !validActions[payload.Action] {
		return nil, nil // not a review-triggering event; not an error
	}

	// Extract installation ID (optional in some payloads)
	var installationID int64
	if payload.Installation != nil {
		installationID = payload.Installation.ID
	}

	return &model.ReviewJob{
		RepoFullName:   payload.Repository.FullName,
		PRNumber:       payload.Number,
		HeadSha:        payload.PullRequest.Head.SHA,
		InstallationID: installationID,
	}, nil
}

// ParseAndValidate is a convenience method that parses and returns an error
// if the action is not a valid review-triggering event.
func (p *WebhookPayloadParser) ParseAndValidate(rawJSON []byte) (*model.ReviewJob, error) {
	job, err := p.Parse(rawJSON)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, fmt.Errorf("unsupported webhook action: not a review-triggering event (must be opened, synchronize, or reopened)")
	}
	return job, nil
}
