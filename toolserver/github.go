package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type githubClient struct {
	token string
	owner string
	repo string
	baseURL string
	httpClient *http.Client
}

type githubRepoInfoOutput struct {
	Owner string `json:"owner"`
	Repo string `json:"repo"`
	FullName string `json:"fullName"`
}

type githubCreateIssueInput struct {
	Title string `json:"title" jsonschema:"Brief title for the issue"`
	Body string `json:"body,omitempty" jsonschema:"Detailed issue description"`
	Labels []string `json:"labels,omitempty" jsonschema:"Issue labels"`
}
type githubCreateIssueOutput struct {
	IssueNumber int `json:"issue_number"`
	URL string `json:"url"`
}
type githubSearchIssuesInput struct {
	Query string `json:"query" jsonschema:"Search query"`
	State string `json:"state,omitempty" jsonschema:"Issue state filter: open, closed, or all"`
}
type githubIssueSummary struct {
	Number int `json:"number"`
	Title string `json:"title"`
	State string `json:"state"`
	URL string `json:"url"`
}
type githubSearchIssuesOutput struct {
	Total int `json:"total"`
	Issues []githubIssueSummary `json:"issues"`
}
type githubCommentIssueInput struct {
	IssueNumber int `json:"issue_number" jsonschema:"Issue number to comment on"`
	Body string `json:"body" jsonschema:"Comment text"`
}
type githubCommentIssueOutput struct {
	CommentID int64 `json:"comment_id"`
	URL string `json:"url"`
}
type githubCloseIssueInput struct {
	IssueNumber int `json:"issue_number" jsonschema:"Issue number to close"`
}
type githubCloseIssueOutput struct {
	IssueNumber int `json:"issue_number"`
	State string `json:"state"`
	URL string `json:"url"`
}

func newGitHubClient() (*githubClient, error) {
	env := map[string]string{
		"GITHUB_TOKEN": os.Getenv("GITHUB_TOKEN"), "GH_TOKEN": os.Getenv("GH_TOKEN"),
		"GH_REPO": os.Getenv("GH_REPO"), "GH_OWNER": os.Getenv("GH_OWNER"),
		"REPO_NAME": os.Getenv("REPO_NAME"), "REPO_OWNER": os.Getenv("REPO_OWNER"),
	}
	return newGitHubClientFromEnv(env, &http.Client{Timeout: 20 * time.Second}, "https://api.github.com")
}

func newGitHubClientFromEnv(env map[string]string, httpClient *http.Client, baseURL string) (*githubClient, error) {
	token := strings.TrimSpace(env["GITHUB_TOKEN"])
	if token == "" { token = strings.TrimSpace(env["GH_TOKEN"]) }
	if token == "" { return nil, errors.New("GitHub credentials are not configured; set GITHUB_TOKEN or GH_TOKEN") }

	repoSetting := strings.TrimSpace(env["GH_REPO"])
	if repoSetting == "" { repoSetting = strings.TrimSpace(env["REPO_NAME"]) }
	if repoSetting == "" { return nil, errors.New("GitHub repository is not configured; set GH_REPO") }
	parts := strings.Split(strings.Trim(repoSetting, "/"), "/")
	if len(parts) == 0 || len(parts) > 2 || parts[0] == "" {
		return nil, fmt.Errorf("invalid GitHub repository %q; use repo or owner/repo", repoSetting)
	}
	owner := strings.TrimSpace(env["GH_OWNER"])
	if owner == "" { owner = strings.TrimSpace(env["REPO_OWNER"]) }
	repo := repoSetting
	if len(parts) == 2 { owner, repo = parts[0], parts[1] }
	if repo == "" { return nil, fmt.Errorf("invalid GitHub repository %q", repoSetting) }
	if httpClient == nil { httpClient = &http.Client{Timeout: 20 * time.Second} }
	if strings.TrimSpace(baseURL) == "" { baseURL = "https://api.github.com" }

	client := &githubClient{token: token, owner: owner, repo: repo, baseURL: strings.TrimRight(baseURL, "/"), httpClient: httpClient}
	if client.owner == "" {
		var user struct { Login string `json:"login"` }
		if err := client.request(context.Background(), http.MethodGet, "/user", nil, &user); err != nil {
			return nil, fmt.Errorf("resolve GitHub account for repository %q: %w", repo, err)
		}
		if strings.TrimSpace(user.Login) == "" { return nil, errors.New("GitHub /user response did not include a login; set GH_OWNER or REPO_OWNER") }
		client.owner = user.Login
	}
	return client, nil
}

func (c *githubClient) repositoryPath() string {
	return "/repos/" + url.PathEscape(c.owner) + "/" + url.PathEscape(c.repo)
}

func (c *githubClient) request(ctx context.Context, method, path string, payload, output any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil { return fmt.Errorf("encode GitHub request: %w", err) }
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil { return fmt.Errorf("create GitHub request: %w", err) }
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if payload != nil { req.Header.Set("Content-Type", "application/json") }

	resp, err := c.httpClient.Do(req)
	if err != nil { return fmt.Errorf("request GitHub API: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("GitHub API error %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	if output != nil {
		if err := json.NewDecoder(resp.Body).Decode(output); err != nil { return fmt.Errorf("decode GitHub API response: %w", err) }
	}
	return nil
}

func githubRepoInfoFromEnv(env map[string]string, httpClient *http.Client, baseURL string) (githubRepoInfoOutput, error) {
	repository := strings.TrimSpace(env["GH_REPO"])
	if repository == "" {
		repository = strings.TrimSpace(env["REPO_NAME"])
	}
	if repository == "" {
		return githubRepoInfoOutput{}, errors.New("GitHub repository is not configured; set GH_REPO")
	}

	parts := strings.Split(strings.Trim(repository, "/"), "/")
	if len(parts) == 0 || len(parts) > 2 || parts[0] == "" {
		return githubRepoInfoOutput{}, fmt.Errorf("invalid GitHub repository %q; use repo or owner/repo", repository)
	}

	owner := strings.TrimSpace(env["GH_OWNER"])
	if owner == "" {
		owner = strings.TrimSpace(env["REPO_OWNER"])
	}
	repo := repository
	if len(parts) == 2 {
		owner, repo = parts[0], parts[1]
	}
	if repo == "" {
		return githubRepoInfoOutput{}, fmt.Errorf("invalid GitHub repository %q", repository)
	}

	if owner == "" {
		token := strings.TrimSpace(env["GITHUB_TOKEN"])
		if token == "" {
			token = strings.TrimSpace(env["GH_TOKEN"])
		}
		if token == "" {
			return githubRepoInfoOutput{}, errors.New("GitHub owner is not configured; set GH_OWNER or REPO_OWNER")
		}
		if httpClient == nil {
			httpClient = &http.Client{Timeout: 20 * time.Second}
		}
		if strings.TrimSpace(baseURL) == "" {
			baseURL = "https://api.github.com"
		}
		client := &githubClient{token: token, httpClient: httpClient, baseURL: strings.TrimRight(baseURL, "/")}
		var user struct { Login string `json:"login"` }
		if err := client.request(context.Background(), http.MethodGet, "/user", nil, &user); err != nil {
			return githubRepoInfoOutput{}, fmt.Errorf("resolve GitHub account for repository %q: %w", repo, err)
		}
		owner = strings.TrimSpace(user.Login)
		if owner == "" {
			return githubRepoInfoOutput{}, errors.New("GitHub /user response did not include a login; set GH_OWNER or REPO_OWNER")
		}
	}

	return githubRepoInfoOutput{Owner: owner, Repo: repo, FullName: owner + "/" + repo}, nil
}

func (c *githubClient) createIssue(ctx context.Context, input githubCreateIssueInput) (githubCreateIssueOutput, error) {
	if strings.TrimSpace(input.Title) == "" { return githubCreateIssueOutput{}, errors.New("title parameter is required") }
	labels := input.Labels
	if labels == nil { labels = []string{} }
	var created struct { Number int `json:"number"`; HTMLURL string `json:"html_url"` }
	err := c.request(ctx, http.MethodPost, c.repositoryPath()+"/issues",
		map[string]any{"title": input.Title, "body": input.Body, "labels": labels}, &created)
	if err != nil { return githubCreateIssueOutput{}, err }
	return githubCreateIssueOutput{IssueNumber: created.Number, URL: created.HTMLURL}, nil
}

func (c *githubClient) searchIssues(ctx context.Context, input githubSearchIssuesInput) (githubSearchIssuesOutput, error) {
	state := strings.TrimSpace(input.State)
	if state == "" { state = "open" }
	if state != "open" && state != "closed" && state != "all" {
		return githubSearchIssuesOutput{}, fmt.Errorf("invalid issue state %q; use open, closed, or all", state)
	}
	parts := []string{"is:issue", "repo:"+c.owner+"/"+c.repo}
	if query := strings.TrimSpace(input.Query); query != "" {
		lower := strings.ToLower(query)
		for _, q := range []string{"repo:", "org:", "user:"} {
			if strings.Contains(lower, q) {
				return githubSearchIssuesOutput{}, fmt.Errorf("query may not contain %q; search is limited to the configured repository", q)
			}
		}
		parts = append(parts, query)
	}
	if state != "all" { parts = append(parts, "is:"+state) }
	params := url.Values{}
	params.Set("q", strings.Join(parts, " "))
	var result struct {
		TotalCount int `json:"total_count"`
		Items []struct {
			Number int `json:"number"`
			Title string `json:"title"`
			State string `json:"state"`
			HTMLURL string `json:"html_url"`
		} `json:"items"`
	}
	if err := c.request(ctx, http.MethodGet, "/search/issues?"+params.Encode(), nil, &result); err != nil {
		return githubSearchIssuesOutput{}, err
	}
	issues := make([]githubIssueSummary, 0, len(result.Items))
	for _, item := range result.Items {
		issues = append(issues, githubIssueSummary{Number:item.Number, Title:item.Title, State:item.State, URL:item.HTMLURL})
	}
	return githubSearchIssuesOutput{Total:result.TotalCount, Issues:issues}, nil
}

func (c *githubClient) commentIssue(ctx context.Context, input githubCommentIssueInput) (githubCommentIssueOutput, error) {
	if input.IssueNumber <= 0 { return githubCommentIssueOutput{}, errors.New("issue_number parameter is required") }
	if strings.TrimSpace(input.Body) == "" { return githubCommentIssueOutput{}, errors.New("body parameter is required") }
	var created struct { ID int64 `json:"id"`; HTMLURL string `json:"html_url"` }
	path := c.repositoryPath()+"/issues/"+strconv.Itoa(input.IssueNumber)+"/comments"
	if err := c.request(ctx, http.MethodPost, path, map[string]string{"body":input.Body}, &created); err != nil {
		return githubCommentIssueOutput{}, err
	}
	return githubCommentIssueOutput{CommentID:created.ID, URL:created.HTMLURL}, nil
}

func (c *githubClient) closeIssue(ctx context.Context, input githubCloseIssueInput) (githubCloseIssueOutput, error) {
	if input.IssueNumber <= 0 { return githubCloseIssueOutput{}, errors.New("issue_number parameter is required") }
	var updated struct { Number int `json:"number"`; State string `json:"state"`; HTMLURL string `json:"html_url"` }
	path := c.repositoryPath()+"/issues/"+strconv.Itoa(input.IssueNumber)
	if err := c.request(ctx, http.MethodPatch, path, map[string]string{"state":"closed"}, &updated); err != nil {
		return githubCloseIssueOutput{}, err
	}
	return githubCloseIssueOutput{IssueNumber:updated.Number, State:updated.State, URL:updated.HTMLURL}, nil
}

func registerGitHubTools(server *mcp.Server, catalog *toolCatalog) error {
	for _, name := range []string{"github.get_repo_info", "github.create_issue", "github.search_issues", "github.comment_issue", "github.closes_issue"} {
		if err := catalog.reserve(name, "GitHub tools"); err != nil { return err }
	}
	mcp.AddTool(server, &mcp.Tool{
		Name: "github.get_repo_info",
		Description: "Get the owner and repository name configured for GitHub operations.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, githubRepoInfoOutput, error) {
		env := map[string]string{
			"GITHUB_TOKEN": os.Getenv("GITHUB_TOKEN"), "GH_TOKEN": os.Getenv("GH_TOKEN"),
			"GH_REPO": os.Getenv("GH_REPO"), "GH_OWNER": os.Getenv("GH_OWNER"),
			"REPO_NAME": os.Getenv("REPO_NAME"), "REPO_OWNER": os.Getenv("REPO_OWNER"),
		}
		out, err := githubRepoInfoFromEnv(env, nil, "")
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:"github.create_issue",
		Description:"Create a new project issue in the configured GitHub repository. This is for project work, not for creating a help-desk ticket. REQUIRED: title. OPTIONAL: body (description), labels (tags for the issue).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input githubCreateIssueInput) (*mcp.CallToolResult, githubCreateIssueOutput, error) {
		client, err := newGitHubClient()
		if err != nil { return nil, githubCreateIssueOutput{}, err }
		out, err := client.createIssue(ctx, input)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:"github.search_issues", Description:"Search project issues in the configured GitHub repository.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input githubSearchIssuesInput) (*mcp.CallToolResult, githubSearchIssuesOutput, error) {
		client, err := newGitHubClient()
		if err != nil { return nil, githubSearchIssuesOutput{}, err }
		out, err := client.searchIssues(ctx, input)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:"github.comment_issue", Description:"Adds a comment to an existing project issue in the configured GitHub repository.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input githubCommentIssueInput) (*mcp.CallToolResult, githubCommentIssueOutput, error) {
		client, err := newGitHubClient()
		if err != nil { return nil, githubCommentIssueOutput{}, err }
		out, err := client.commentIssue(ctx, input)
		return nil, out, err
	})
	mcp.AddTool(server, &mcp.Tool{
		Name:"github.closes_issue", Description:"Closes an existing project issue in the configured GitHub repository. Use only when the user explicitly asks to close that project issue.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input githubCloseIssueInput) (*mcp.CallToolResult, githubCloseIssueOutput, error) {
		client, err := newGitHubClient()
		if err != nil { return nil, githubCloseIssueOutput{}, err }
		out, err := client.closeIssue(ctx, input)
		return nil, out, err
	})
	return nil
}
