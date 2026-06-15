package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// TestRunBrowseNoAuth 验证未登录时报错。
func TestRunBrowseNoAuth(t *testing.T) {
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Token: ""}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := browseOptions{}
	err := runBrowse(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("期望未登录错误，实际: %v", err)
	}
}

// TestRunBrowseMutuallyExclusiveOptions 验证互斥选项检查。
func TestRunBrowseMutuallyExclusiveOptions(t *testing.T) {
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := browseOptions{
		repo:  true,
		pr:    "123",
		issue: "456",
	}
	err := runBrowse(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "只能指定一个选项") {
		t.Errorf("期望互斥选项错误，实际: %v", err)
	}
}

// TestRunBrowseInvalidPRNumber 验证无效 PR 编号。
func TestRunBrowseInvalidPRNumber(t *testing.T) {
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := browseOptions{pr: "invalid"}
	err := runBrowse(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "无效的 PR 编号") {
		t.Errorf("期望无效 PR 编号错误，实际: %v", err)
	}
}

// TestRunBrowseInvalidIssueNumber 验证无效 Issue 编号。
func TestRunBrowseInvalidIssueNumber(t *testing.T) {
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := browseOptions{issue: "abc"}
	err := runBrowse(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "无效的 Issue 编号") {
		t.Errorf("期望无效 Issue 编号错误，实际: %v", err)
	}
}

// TestRunBrowseInvalidCommitSHA 验证无效提交 SHA。
func TestRunBrowseInvalidCommitSHA(t *testing.T) {
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out: &bytes.Buffer{},
	}
	opts := browseOptions{commit: "abc"}
	err := runBrowse(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "无效的提交 SHA") {
		t.Errorf("期望无效提交 SHA 错误，实际: %v", err)
	}
}

// TestRunBrowseRepoSuccess 验证打开仓库主页成功场景。
func TestRunBrowseRepoSuccess(t *testing.T) {
	out := &bytes.Buffer{}
	opened := ""
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com", Token: "tok"}, nil
		},
		openBrowser: func(url string) error {
			opened = url
			return nil
		},
		out: out,
	}
	opts := browseOptions{}
	err := runBrowse(context.Background(), opts, env)
	if err != nil {
		t.Fatalf("runBrowse 返回错误: %v", err)
	}
	if !strings.Contains(opened, "gitee.com/owner/repo") {
		t.Errorf("打开的 URL = %s, 期望包含 'gitee.com/owner/repo'", opened)
	}
	if !strings.Contains(out.String(), "已在浏览器中打开") {
		t.Errorf("输出 = %s, 期望包含 '已在浏览器中打开'", out.String())
	}
}

// TestRunBrowsePRSuccess 验证打开 PR 成功场景。
func TestRunBrowsePRSuccess(t *testing.T) {
	out := &bytes.Buffer{}
	opened := ""
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com", Token: "tok"}, nil
		},
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			if number != 123 {
				t.Errorf("number = %d, 期望 123", number)
			}
			return &api.PullRequest{Number: 123}, nil
		},
		openBrowser: func(url string) error {
			opened = url
			return nil
		},
		out: out,
	}
	opts := browseOptions{pr: "123"}
	err := runBrowse(context.Background(), opts, env)
	if err != nil {
		t.Fatalf("runBrowse 返回错误: %v", err)
	}
	if !strings.Contains(opened, "/pulls/123") {
		t.Errorf("打开的 URL = %s, 期望包含 '/pulls/123'", opened)
	}
}

// TestRunBrowseDefaultHostStripsAPIPath 验证使用 config.DefaultHost (带 /api/v5)
// 时，浏览器打开的 URL 不会带上 /api/v5 路径段。这是回归测试：保证 browse 不会
// 误把 API base URL 当成 Web host。
func TestRunBrowseDefaultHostStripsAPIPath(t *testing.T) {
	out := &bytes.Buffer{}
	opened := ""
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: config.DefaultHost, Token: "tok"}, nil
		},
		openBrowser: func(url string) error {
			opened = url
			return nil
		},
		out: out,
	}
	err := runBrowse(context.Background(), browseOptions{}, env)
	if err != nil {
		t.Fatalf("runBrowse 返回错误: %v", err)
	}
	want := "https://gitee.com/owner/repo"
	if opened != want {
		t.Errorf("打开的 URL = %q, 期望 %q", opened, want)
	}
	if strings.Contains(opened, "/api/v5") {
		t.Errorf("打开的 URL 不应包含 /api/v5，实际: %q", opened)
	}
}

// TestRunBrowseIssueWithDefaultHost 验证 --issue 在默认 host 下也能拼出正确 Web URL。
func TestRunBrowseIssueWithDefaultHost(t *testing.T) {
	out := &bytes.Buffer{}
	opened := ""
	env := browseEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: config.DefaultHost, Token: "tok"}, nil
		},
		getIssue: func(ctx context.Context, host, token, owner, repo, number string) (*api.Issue, error) {
			return &api.Issue{Number: "456"}, nil
		},
		openBrowser: func(url string) error {
			opened = url
			return nil
		},
		out: out,
	}
	err := runBrowse(context.Background(), browseOptions{issue: "456"}, env)
	if err != nil {
		t.Fatalf("runBrowse 返回错误: %v", err)
	}
	want := "https://gitee.com/owner/repo/issues/456"
	if opened != want {
		t.Errorf("打开的 URL = %q, 期望 %q", opened, want)
	}
}

// TestApiHostToWebHost 验证 API host 到 Web host 的转换覆盖各类 host 形态。
func TestApiHostToWebHost(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"默认 host", "https://gitee.com/api/v5", "https://gitee.com"},
		{"末尾带斜杠", "https://gitee.com/api/v5/", "https://gitee.com"},
		{"无 /api/v5 后缀", "https://gitee.com", "https://gitee.com"},
		{"自定义企业 host", "https://gitee.example.com/api/v5", "https://gitee.example.com"},
		{"无协议前缀", "gitee.com/api/v5", "https://gitee.com"},
		{"空字符串兜底", "", "https://gitee.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := apiHostToWebHost(tt.input)
			if got != tt.expected {
				t.Errorf("apiHostToWebHost(%q) = %q, 期望 %q", tt.input, got, tt.expected)
			}
		})
	}
}

