package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// TestRunSearchReposNoAuth 验证未登录时报错。
func TestRunSearchReposNoAuth(t *testing.T) {
	env := searchReposEnv{
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: ""}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
	}
	err := runSearchRepos(context.Background(), searchReposOptions{query: "cli", order: "desc", limit: 30}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("期望未登录错误，实际: %v", err)
	}
}

// TestRunSearchReposSuccess 验证成功搜索仓库并渲染表格。
func TestRunSearchReposSuccess(t *testing.T) {
	out := &bytes.Buffer{}
	env := searchReposEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		searchRepos: func(ctx context.Context, host, token string, input *api.SearchRepositoriesInput) ([]api.Repository, error) {
			if input.Query != "cli" {
				t.Errorf("query = %q, 期望 cli", input.Query)
			}
			return []api.Repository{
				{FullName: "oschina/cli", Language: "Go", StargazersCount: 42, ForksCount: 7, Description: "a tool"},
			}, nil
		},
		out:   out,
		isTTY: func() bool { return false },
	}

	err := runSearchRepos(context.Background(), searchReposOptions{query: "cli", order: "desc", limit: 30}, env)
	if err != nil {
		t.Fatalf("runSearchRepos 返回错误: %v", err)
	}
	for _, want := range []string{"oschina/cli", "Go", "42", "a tool"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, out.String())
		}
	}
}

// TestRunSearchReposJSON 验证 --json 输出原始 JSON。
func TestRunSearchReposJSON(t *testing.T) {
	out := &bytes.Buffer{}
	env := searchReposEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		searchRepos: func(ctx context.Context, host, token string, input *api.SearchRepositoriesInput) ([]api.Repository, error) {
			return []api.Repository{{FullName: "a/b"}}, nil
		},
		out:   out,
		isTTY: func() bool { return false },
	}
	err := runSearchRepos(context.Background(), searchReposOptions{query: "x", order: "desc", limit: 30, jsonOut: true}, env)
	if err != nil {
		t.Fatalf("runSearchRepos 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), `"full_name": "a/b"`) {
		t.Errorf("JSON 输出不符合预期:\n%s", out.String())
	}
}

// TestRunSearchReposInvalidOrder 验证非法 order 在调用前被拒绝。
func TestRunSearchReposInvalidOrder(t *testing.T) {
	env := searchReposEnv{
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tok"}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
	}
	err := runSearchRepos(context.Background(), searchReposOptions{query: "x", order: "up", limit: 30}, env)
	if err == nil || !strings.Contains(err.Error(), "order") {
		t.Errorf("期望 order 校验错误，实际: %v", err)
	}
}

// TestRunSearchReposEmptyResult 验证空结果的提示文案。
func TestRunSearchReposEmptyResult(t *testing.T) {
	out := &bytes.Buffer{}
	env := searchReposEnv{
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tok"}, nil },
		searchRepos: func(ctx context.Context, host, token string, input *api.SearchRepositoriesInput) ([]api.Repository, error) {
			return nil, nil
		},
		out:   out,
		isTTY: func() bool { return false },
	}
	err := runSearchRepos(context.Background(), searchReposOptions{query: "zzz", order: "desc", limit: 30}, env)
	if err != nil {
		t.Fatalf("runSearchRepos 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), "没有找到") {
		t.Errorf("输出缺少空结果提示:\n%s", out.String())
	}
}

// TestRunSearchIssuesSuccess 验证成功搜索 Issue 并渲染来源仓库列。
func TestRunSearchIssuesSuccess(t *testing.T) {
	out := &bytes.Buffer{}
	fixedNow := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	env := searchIssuesEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		searchIssues: func(ctx context.Context, host, token string, input *api.SearchIssuesInput) ([]api.Issue, error) {
			if input.Repo != "oschina/git-osc" {
				t.Errorf("repo = %q, 期望 oschina/git-osc", input.Repo)
			}
			return []api.Issue{
				{
					Number:     "I1",
					Title:      "a bug",
					State:      "closed",
					User:       api.User{Login: "bob"},
					CreatedAt:  "2026-06-14T12:00:00+08:00",
					Repository: &api.Repository{FullName: "oschina/git-osc"},
				},
			}, nil
		},
		out:   out,
		isTTY: func() bool { return false },
		now:   func() time.Time { return fixedNow },
	}

	opts := searchIssuesOptions{query: "bug", repo: "oschina/git-osc", state: "closed", order: "desc", limit: 30}
	err := runSearchIssues(context.Background(), opts, env)
	if err != nil {
		t.Fatalf("runSearchIssues 返回错误: %v", err)
	}
	for _, want := range []string{"I1", "oschina/git-osc", "a bug", "bob"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, out.String())
		}
	}
}

// TestRunSearchIssuesInvalidState 验证非法 state 被拒绝。
func TestRunSearchIssuesInvalidState(t *testing.T) {
	env := searchIssuesEnv{
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tok"}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
		now:        time.Now,
	}
	err := runSearchIssues(context.Background(), searchIssuesOptions{query: "x", state: "merged", order: "desc", limit: 30}, env)
	if err == nil || !strings.Contains(err.Error(), "state") {
		t.Errorf("期望 state 校验错误，实际: %v", err)
	}
}

// TestRunSearchUsersSuccess 验证成功搜索用户。
func TestRunSearchUsersSuccess(t *testing.T) {
	out := &bytes.Buffer{}
	env := searchUsersEnv{
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		searchUsers: func(ctx context.Context, host, token string, input *api.SearchUsersInput) ([]api.User, error) {
			return []api.User{{Login: "zhangsan", Name: "张三", HTMLURL: "https://gitee.com/zhangsan"}}, nil
		},
		out:   out,
		isTTY: func() bool { return false },
	}
	err := runSearchUsers(context.Background(), searchUsersOptions{query: "zhang", order: "desc", limit: 30}, env)
	if err != nil {
		t.Fatalf("runSearchUsers 返回错误: %v", err)
	}
	for _, want := range []string{"zhangsan", "张三", "https://gitee.com/zhangsan"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, out.String())
		}
	}
}

// TestRunSearchUsersInvalidSort 验证非法 sort 被拒绝。
func TestRunSearchUsersInvalidSort(t *testing.T) {
	env := searchUsersEnv{
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tok"}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
	}
	err := runSearchUsers(context.Background(), searchUsersOptions{query: "x", sort: "stars", order: "desc", limit: 30}, env)
	if err == nil || !strings.Contains(err.Error(), "sort") {
		t.Errorf("期望 sort 校验错误，实际: %v", err)
	}
}

// TestValidateSearchCommon 验证公共参数校验。
func TestValidateSearchCommon(t *testing.T) {
	if err := validateSearchCommon("desc", 30); err != nil {
		t.Errorf("合法参数不应报错: %v", err)
	}
	if err := validateSearchCommon("sideways", 30); err == nil {
		t.Error("期望非法 order 报错")
	}
	if err := validateSearchCommon("desc", 0); err == nil {
		t.Error("期望 limit=0 报错")
	}
	if err := validateSearchCommon("desc", 101); err == nil {
		t.Error("期望 limit=101 报错")
	}
}
