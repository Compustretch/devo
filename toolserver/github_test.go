package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubGetRepoInfoUsesConfiguredRepositoryWithoutToken(t *testing.T) {
	got, err := githubRepoInfoFromEnv(map[string]string{
		"GH_REPO": "octo/project",
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	want := githubRepoInfoOutput{Owner: "octo", Repo: "project", FullName: "octo/project"}
	if got != want {
		t.Fatalf("githubRepoInfoFromEnv() = %+v, want %+v", got, want)
	}
}

func TestGitHubGetRepoInfoResolvesOwnerForRepositoryName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected owner lookup request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\\"login\\":\\"octo\\"}"))
	}))
	defer server.Close()

	got, err := githubRepoInfoFromEnv(map[string]string{
		"GITHUB_TOKEN": "test-token",
		"GH_REPO": "project",
	}, server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	want := githubRepoInfoOutput{Owner: "octo", Repo: "project", FullName: "octo/project"}
	if got != want {
		t.Fatalf("githubRepoInfoFromEnv() = %+v, want %+v", got, want)
	}
}

func TestGitHubGetRepoInfoRejectsMissingRepositoryAndOwner(t *testing.T) {
	if _, err := githubRepoInfoFromEnv(map[string]string{}, nil, ""); err == nil {
		t.Fatal("missing repository should be rejected")
	}
	if _, err := githubRepoInfoFromEnv(map[string]string{"GH_REPO": "project"}, nil, ""); err == nil {
		t.Fatal("missing owner and credentials should be rejected")
	}
}

func TestGitHubToolsUseConfiguredRepositoryAndPreserveOutputShapes(t *testing.T) {
	var searchQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/octo/project/issues":
			var body struct {
				Title  string   `json:"title"`
				Body   string   `json:"body"`
				Labels []string `json:"labels"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create issue body: %v", err)
			}
			if body.Title != "Fix login" || body.Body != "Login fails" || len(body.Labels) != 1 || body.Labels[0] != "bug" {
				t.Errorf("create issue body = %+v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{\"number\":42,\"html_url\":\"https://github.com/octo/project/issues/42\"}"))
		case r.Method == http.MethodGet && r.URL.Path == "/search/issues":
			searchQuery = r.URL.Query().Get("q")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{\"total_count\":1,\"items\":[{\"number\":42,\"title\":\"Fix login\",\"state\":\"open\",\"html_url\":\"https://github.com/octo/project/issues/42\"}]}"))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/octo/project/issues/42/comments":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["body"] != "Confirmed" {
				t.Errorf("comment body = %v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{\"id\":1234,\"html_url\":\"https://github.com/octo/project/issues/42#issuecomment-1234\"}"))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/octo/project/issues/42":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["state"] != "closed" {
				t.Errorf("close issue body = %v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{\"number\":42,\"state\":\"closed\",\"html_url\":\"https://github.com/octo/project/issues/42\"}"))
		default:
			t.Errorf("unexpected GitHub request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := newGitHubClientFromEnv(map[string]string{
		"GITHUB_TOKEN": "test-token",
		"GH_REPO":      "octo/project",
	}, server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	created, err := client.createIssue(context.Background(), githubCreateIssueInput{
		Title: "Fix login", Body: "Login fails", Labels: []string{"bug"},
	})
	if err != nil || created.IssueNumber != 42 || created.URL != "https://github.com/octo/project/issues/42" {
		t.Fatalf("createIssue = %+v, %v", created, err)
	}

	found, err := client.searchIssues(context.Background(), githubSearchIssuesInput{Query: "login"})
	if err != nil || found.Total != 1 || len(found.Issues) != 1 || found.Issues[0].Number != 42 {
		t.Fatalf("searchIssues = %+v, %v", found, err)
	}
	for _, want := range []string{"is:issue", "repo:octo/project", "login", "is:open"} {
		if !strings.Contains(searchQuery, want) {
			t.Errorf("search query %q does not include %q", searchQuery, want)
		}
	}

	commented, err := client.commentIssue(context.Background(), githubCommentIssueInput{IssueNumber: 42, Body: "Confirmed"})
	if err != nil || commented.CommentID != 1234 || !strings.Contains(commented.URL, "issuecomment-1234") {
		t.Fatalf("commentIssue = %+v, %v", commented, err)
	}

	closed, err := client.closeIssue(context.Background(), githubCloseIssueInput{IssueNumber: 42})
	if err != nil || closed.IssueNumber != 42 || closed.State != "closed" {
		t.Fatalf("closeIssue = %+v, %v", closed, err)
	}
}

func TestGitHubClientResolvesRepositoryOwnerFromAuthenticatedUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected owner lookup request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"login\":\"octo\"}"))
	}))
	defer server.Close()

	client, err := newGitHubClientFromEnv(map[string]string{
		"GH_TOKEN": "test-token",
		"GH_REPO":  "project",
	}, server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if client.owner != "octo" || client.repo != "project" {
		t.Fatalf("resolved repository = %s/%s, want octo/project", client.owner, client.repo)
	}
}

func TestGitHubSearchIssuesRejectsScopeQualifiers(t *testing.T) {
	var requests int
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		gotQuery = r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"total_count":0,"items":[]}`))
	}))
	defer server.Close()

	client, err := newGitHubClientFromEnv(map[string]string{
		"GITHUB_TOKEN": "test-token",
		"GH_REPO":      "octo/project",
	}, server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{
		"repo:other/private",
		"login REPO:other/private",
		"-repo:octo/project",
		"org:other",
		"user:other",
		"RePo:other/private",
	} {
		if _, err := client.searchIssues(context.Background(), githubSearchIssuesInput{Query: query}); err == nil {
			t.Errorf("query %q should be rejected", query)
		}
	}
	if requests != 0 {
		t.Fatalf("rejected queries made %d GitHub requests, want 0", requests)
	}

	if _, err := client.searchIssues(context.Background(), githubSearchIssuesInput{Query: "login bug"}); err != nil {
		t.Fatalf("plain query rejected: %v", err)
	}
	if requests != 1 || !strings.Contains(gotQuery, "repo:octo/project") || !strings.Contains(gotQuery, "login bug") {
		t.Fatalf("plain query sent %d requests with q = %q", requests, gotQuery)
	}
}

func TestGitHubClientRejectsMissingCredentialsAndInvalidState(t *testing.T) {
	if _, err := newGitHubClientFromEnv(map[string]string{"GH_REPO": "octo/project"}, nil, ""); err == nil {
		t.Fatal("missing token should be rejected")
	}
	client, err := newGitHubClientFromEnv(map[string]string{
		"GITHUB_TOKEN": "token",
		"GH_REPO":      "octo/project",
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.searchIssues(context.Background(), githubSearchIssuesInput{Query: "x", State: "pending"}); err == nil {
		t.Fatal("invalid state should be rejected")
	}
}
