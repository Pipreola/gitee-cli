package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSearchRepositoriesSuccess 验证搜索仓库请求路径、查询参数与响应解析。
func TestSearchRepositoriesSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/repositories" {
			t.Errorf("请求路径 = %q, 期望 /search/repositories", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("q") != "cli" {
			t.Errorf("q = %q, 期望 cli", q.Get("q"))
		}
		if q.Get("owner") != "oschina" {
			t.Errorf("owner = %q, 期望 oschina", q.Get("owner"))
		}
		if q.Get("language") != "Go" {
			t.Errorf("language = %q, 期望 Go", q.Get("language"))
		}
		if q.Get("fork") != "true" {
			t.Errorf("fork = %q, 期望 true", q.Get("fork"))
		}
		if q.Get("sort") != "stars_count" {
			t.Errorf("sort = %q, 期望 stars_count", q.Get("sort"))
		}
		if q.Get("per_page") != "10" {
			t.Errorf("per_page = %q, 期望 10", q.Get("per_page"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"full_name":"oschina/cli","name":"cli","language":"Go","stargazers_count":42,"forks_count":7,"description":"a tool"}]`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok")
	repos, err := client.SearchRepositories(context.Background(), &SearchRepositoriesInput{
		Query:    "cli",
		Owner:    "oschina",
		Language: "Go",
		Fork:     true,
		Sort:     "stars_count",
		PerPage:  10,
	})
	if err != nil {
		t.Fatalf("SearchRepositories 返回错误: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("结果数量 = %d, 期望 1", len(repos))
	}
	if repos[0].FullName != "oschina/cli" || repos[0].StargazersCount != 42 {
		t.Errorf("解析结果 = %+v, 不符合预期", repos[0])
	}
}

// TestSearchRepositoriesEmptyQuery 验证空关键字在调用 API 前即被拒绝。
func TestSearchRepositoriesEmptyQuery(t *testing.T) {
	client := NewClient("https://gitee.com/api/v5", "tok")
	if _, err := client.SearchRepositories(context.Background(), &SearchRepositoriesInput{Query: "  "}); err == nil {
		t.Fatal("期望空关键字返回错误，实际为 nil")
	}
	if _, err := client.SearchRepositories(context.Background(), nil); err == nil {
		t.Fatal("期望 nil input 返回错误，实际为 nil")
	}
}

// TestSearchIssuesSuccess 验证搜索 Issue 请求参数与跨仓库字段解析。
func TestSearchIssuesSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/issues" {
			t.Errorf("请求路径 = %q, 期望 /search/issues", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("q") != "bug" {
			t.Errorf("q = %q, 期望 bug", q.Get("q"))
		}
		if q.Get("repo") != "oschina/git-osc" {
			t.Errorf("repo = %q, 期望 oschina/git-osc", q.Get("repo"))
		}
		if q.Get("state") != "closed" {
			t.Errorf("state = %q, 期望 closed", q.Get("state"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"number":"I1","title":"a bug","state":"closed","user":{"login":"bob"},"repository":{"full_name":"oschina/git-osc"}}]`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok")
	issues, err := client.SearchIssues(context.Background(), &SearchIssuesInput{
		Query: "bug",
		Repo:  "oschina/git-osc",
		State: "closed",
	})
	if err != nil {
		t.Fatalf("SearchIssues 返回错误: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("结果数量 = %d, 期望 1", len(issues))
	}
	if issues[0].Repository == nil || issues[0].Repository.FullName != "oschina/git-osc" {
		t.Errorf("repository 字段解析失败: %+v", issues[0].Repository)
	}
}

// TestSearchUsersSuccess 验证搜索用户请求参数与响应解析。
func TestSearchUsersSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/users" {
			t.Errorf("请求路径 = %q, 期望 /search/users", r.URL.Path)
		}
		if r.URL.Query().Get("q") != "zhang" {
			t.Errorf("q = %q, 期望 zhang", r.URL.Query().Get("q"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"login":"zhangsan","name":"张三","html_url":"https://gitee.com/zhangsan"}]`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok")
	users, err := client.SearchUsers(context.Background(), &SearchUsersInput{Query: "zhang"})
	if err != nil {
		t.Fatalf("SearchUsers 返回错误: %v", err)
	}
	if len(users) != 1 || users[0].Login != "zhangsan" {
		t.Errorf("解析结果 = %+v, 不符合预期", users)
	}
}

// TestSetPullRequestDraftSuccess 验证 PATCH 请求体携带 draft 字段并解析响应。
func TestSetPullRequestDraftSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %q, 期望 PATCH", r.Method)
		}
		if r.URL.Path != "/repos/owner/repo/pulls/123" {
			t.Errorf("请求路径 = %q, 不符合预期", r.URL.Path)
		}
		var body map[string]bool
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("解析请求体失败: %v", err)
		}
		if v, ok := body["draft"]; !ok || v != false {
			t.Errorf("请求体 draft = %v, 期望 false", body["draft"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"number":123,"title":"feat","state":"open","draft":false,"html_url":"https://gitee.com/owner/repo/pulls/123"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok")
	pr, err := client.SetPullRequestDraft(context.Background(), "owner", "repo", 123, false)
	if err != nil {
		t.Fatalf("SetPullRequestDraft 返回错误: %v", err)
	}
	if pr.Number != 123 || pr.Draft != false {
		t.Errorf("解析结果 = %+v, 不符合预期", pr)
	}
}

// TestSetPullRequestDraftValidation 验证参数校验。
func TestSetPullRequestDraftValidation(t *testing.T) {
	client := NewClient("https://gitee.com/api/v5", "tok")
	if _, err := client.SetPullRequestDraft(context.Background(), "", "repo", 1, false); err == nil {
		t.Error("期望空 owner 返回错误")
	}
	if _, err := client.SetPullRequestDraft(context.Background(), "owner", "repo", 0, false); err == nil {
		t.Error("期望非法编号返回错误")
	}
}
