package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/google/go-github/v68/github"
)

// GitHubClient wraps go-github v68 for PR and file operations.
type GitHubClient struct {
	client    *github.Client
	rawClient *http.Client
	token     string
}

// NewGitHubClient creates a new GitHub client with the given access token.
func NewGitHubClient(token string) *GitHubClient {
	tp := github.BasicAuthTransport{
		Username: "codemate-bot",
		Password: token,
	}
	client := github.NewClient(tp.Client())

	return &GitHubClient{
		client:    client,
		rawClient: tp.Client(),
		token:     token,
	}
}

// NewGitHubClientWithTransport creates a client using a custom HTTP transport.
func NewGitHubClientWithTransport(client *github.Client) *GitHubClient {
	return &GitHubClient{
		client:    client,
		rawClient: client.Client(),
	}
}

// FetchPR retrieves pull request details.
func (gc *GitHubClient) FetchPR(ctx context.Context, owner, repo string, number int) (*github.PullRequest, error) {
	pr, _, err := gc.client.PullRequests.Get(ctx, owner, repo, number)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch PR #%d in %s/%s: %w", number, owner, repo, err)
	}
	return pr, nil
}

// FetchDiff retrieves the raw diff for a pull request using the diff media type.
func (gc *GitHubClient) FetchDiff(ctx context.Context, owner, repo string, number int) (string, error) {
	// Use the raw client with Accept header for diff media type
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls/%d", owner, repo, number)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create diff request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3.diff")
	req.Header.Set("Authorization", "Bearer "+gc.token)

	resp, err := gc.rawClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch diff for PR #%d: %w", number, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read diff response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("diff API returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	return string(body), nil
}

// FetchFile retrieves the content of a single file from a repository at a given ref.
func (gc *GitHubClient) FetchFile(ctx context.Context, owner, repo, path, ref string) (string, error) {
	opts := &github.RepositoryContentGetOptions{Ref: ref}
	fileContent, _, _, err := gc.client.Repositories.GetContents(ctx, owner, repo, path, opts)
	if err != nil {
		return "", fmt.Errorf("failed to fetch file %s at ref %s: %w", path, ref, err)
	}
	if fileContent == nil {
		return "", fmt.Errorf("file %s not found at ref %s", path, ref)
	}
	content, err := fileContent.GetContent()
	if err != nil {
		return "", fmt.Errorf("failed to decode file content for %s: %w", path, err)
	}
	return content, nil
}

// FetchFiles retrieves the content of multiple files from the repository at a given ref.
func (gc *GitHubClient) FetchFiles(ctx context.Context, owner, repo string, paths []string, ref string) (map[string]string, error) {
	results := make(map[string]string, len(paths))
	for _, path := range paths {
		content, err := gc.FetchFile(ctx, owner, repo, path, ref)
		if err != nil {
			// Log the error but continue with other files
			fmt.Fprintf(os.Stderr, "warning: failed to fetch file %s: %v\n", path, err)
			continue
		}
		results[path] = content
	}
	return results, nil
}

// ListRootJavaFiles lists all Java files in the root-level directories of a repository.
// It scans the repo tree at the given ref and returns paths ending in .java.
func (gc *GitHubClient) ListRootJavaFiles(ctx context.Context, owner, repo, ref string) ([]string, error) {
	// Fetch the root tree
	tree, _, err := gc.client.Git.GetTree(ctx, owner, repo, ref, true)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch tree at ref %s: %w", ref, err)
	}

	var javaFiles []string
	for _, entry := range tree.Entries {
		if entry.GetType() == "blob" && strings.HasSuffix(entry.GetPath(), ".java") {
			javaFiles = append(javaFiles, entry.GetPath())
		}
	}

	return javaFiles, nil
}

// ListPRChangedFiles lists all files changed in a pull request.
func (gc *GitHubClient) ListPRChangedFiles(ctx context.Context, owner, repo string, number int) ([]*github.CommitFile, error) {
	files, _, err := gc.client.PullRequests.ListFiles(ctx, owner, repo, number, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list files for PR #%d: %w", number, err)
	}
	return files, nil
}

// ListRootFiles lists all file paths in the root directory of a repository at the given ref.
func (gc *GitHubClient) ListRootFiles(ctx context.Context, owner, repo, ref string) ([]string, error) {
	tree, _, err := gc.client.Git.GetTree(ctx, owner, repo, ref, false)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch root tree at ref %s: %w", ref, err)
	}

	var files []string
	for _, entry := range tree.Entries {
		if entry.GetType() == "blob" {
			files = append(files, entry.GetPath())
		}
	}
	return files, nil
}
