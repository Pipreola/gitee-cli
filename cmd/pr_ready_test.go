package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// TestRunPRReadyNoAuth 验证未登录时报错。
func TestRunPRReadyNoAuth(t *testing.T) {
	env := prReadyEnv{
		git:        &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: ""}, nil },
		out:        &bytes.Buffer{},
	}
	err := runPRReady(context.Background(), prReadyOptions{number: 123}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("期望未登录错误，实际: %v", err)
	}
}

// TestRunPRReadySuccess 验证草稿 PR 成功转为正式 PR，setDraft 收到 draft=false。
func TestRunPRReadySuccess(t *testing.T) {
	out := &bytes.Buffer{}
	var gotDraft bool
	var setCalled bool
	env := prReadyEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			return &api.PullRequest{Number: 123, Title: "feat", State: "open", Draft: true}, nil
		},
		setDraft: func(ctx context.Context, host, token, owner, repo string, number int64, draft bool) (*api.PullRequest, error) {
			setCalled = true
			gotDraft = draft
			return &api.PullRequest{
				Number:  123,
				Title:   "feat",
				State:   "open",
				Draft:   false,
				HTMLURL: "https://gitee.com/owner/repo/pulls/123",
			}, nil
		},
		out: out,
	}

	err := runPRReady(context.Background(), prReadyOptions{number: 123}, env)
	if err != nil {
		t.Fatalf("runPRReady 返回错误: %v", err)
	}
	if !setCalled {
		t.Fatal("setDraft 未被调用")
	}
	if gotDraft != false {
		t.Errorf("setDraft draft = %v, 期望 false", gotDraft)
	}
	for _, want := range []string{"PR #123", "已转为正式 PR", "feat"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, out.String())
		}
	}
}

// TestRunPRReadyUndo 验证 --undo 将正式 PR 转回草稿，setDraft 收到 draft=true。
func TestRunPRReadyUndo(t *testing.T) {
	out := &bytes.Buffer{}
	var gotDraft bool
	env := prReadyEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			return &api.PullRequest{Number: 123, Title: "feat", State: "open", Draft: false}, nil
		},
		setDraft: func(ctx context.Context, host, token, owner, repo string, number int64, draft bool) (*api.PullRequest, error) {
			gotDraft = draft
			return &api.PullRequest{Number: 123, Title: "feat", State: "open", Draft: true}, nil
		},
		out: out,
	}

	err := runPRReady(context.Background(), prReadyOptions{number: 123, undo: true}, env)
	if err != nil {
		t.Fatalf("runPRReady 返回错误: %v", err)
	}
	if gotDraft != true {
		t.Errorf("setDraft draft = %v, 期望 true", gotDraft)
	}
	if !strings.Contains(out.String(), "已转为草稿") {
		t.Errorf("输出缺少 已转为草稿:\n%s", out.String())
	}
}

// TestRunPRReadyIdempotent 验证已是正式 PR 时不调用 setDraft。
func TestRunPRReadyIdempotent(t *testing.T) {
	out := &bytes.Buffer{}
	env := prReadyEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			return &api.PullRequest{Number: 123, Title: "feat", State: "open", Draft: false}, nil
		},
		setDraft: func(ctx context.Context, host, token, owner, repo string, number int64, draft bool) (*api.PullRequest, error) {
			t.Fatal("已是正式 PR 时不应调用 setDraft")
			return nil, nil
		},
		out: out,
	}

	err := runPRReady(context.Background(), prReadyOptions{number: 123}, env)
	if err != nil {
		t.Fatalf("runPRReady 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), "已经是正式 PR") {
		t.Errorf("输出缺少幂等提示:\n%s", out.String())
	}
}

// TestRunPRReadyNotOpen 验证非 open 状态的 PR 被拒绝。
func TestRunPRReadyNotOpen(t *testing.T) {
	env := prReadyEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			return &api.PullRequest{Number: 123, Title: "feat", State: "merged", Draft: true}, nil
		},
		out: &bytes.Buffer{},
	}

	err := runPRReady(context.Background(), prReadyOptions{number: 123}, env)
	if err == nil || !strings.Contains(err.Error(), "open") {
		t.Errorf("期望非 open 状态错误，实际: %v", err)
	}
}
