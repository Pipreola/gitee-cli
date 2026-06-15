package cmd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

func TestReleaseDelete_NoAuth(t *testing.T) {
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: ""}, nil },
		in:         strings.NewReader("y\n"),
		out:        &bytes.Buffer{},
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "1", confirm: true}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("期望未登录错误，实际: %v", err)
	}
}

func TestReleaseDelete_ByID_Confirmed(t *testing.T) {
	called := int64(0)
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			t.Fatal("by-tag 不应被调用")
			return nil, nil
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error {
			called = id
			return nil
		},
		in:  strings.NewReader(""),
		out: &bytes.Buffer{},
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "12345", confirm: true}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if called != 12345 {
		t.Errorf("期望删除 id=12345，实际 %d", called)
	}
}

func TestReleaseDelete_ByTag(t *testing.T) {
	var lookedUp string
	called := int64(0)
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			lookedUp = tag
			return &api.Release{ID: 7, TagName: tag}, nil
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error {
			called = id
			return nil
		},
		in:  strings.NewReader(""),
		out: &bytes.Buffer{},
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "v1.0.0", confirm: true}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if lookedUp != "v1.0.0" {
		t.Errorf("期望按 tag=v1.0.0 查询，实际 %q", lookedUp)
	}
	if called != 7 {
		t.Errorf("期望删除 id=7，实际 %d", called)
	}
}

func TestReleaseDelete_ConfirmYes(t *testing.T) {
	called := int64(0)
	var buf bytes.Buffer
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			return &api.Release{ID: 1, TagName: tag}, nil
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error { called = id; return nil },
		in:            strings.NewReader("y\n"),
		out:           &buf,
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "9", confirm: false}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if called != 9 {
		t.Errorf("确认 y 应触发删除，实际 called=%d", called)
	}
	if !strings.Contains(buf.String(), "确认删除") {
		t.Errorf("应显示确认提示: %s", buf.String())
	}
}

func TestReleaseDelete_ConfirmNo(t *testing.T) {
	deleted := false
	var buf bytes.Buffer
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			return &api.Release{ID: 1, TagName: tag}, nil
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error { deleted = true; return nil },
		in:            strings.NewReader("n\n"),
		out:           &buf,
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "9", confirm: false}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if deleted {
		t.Error("用户拒绝时不应触发删除")
	}
	if !strings.Contains(buf.String(), "已取消") {
		t.Errorf("拒绝时应给出取消提示: %s", buf.String())
	}
}

func TestReleaseDelete_LookupError(t *testing.T) {
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			return nil, errors.New("not found")
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error { return nil },
		in:            strings.NewReader(""),
		out:           &bytes.Buffer{},
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "v0.0.0", confirm: true}, env)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("期望传播查询错误，实际: %v", err)
	}
}

func TestReleaseDelete_APIError(t *testing.T) {
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			return &api.Release{ID: 1}, nil
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error {
			return errors.New("api boom")
		},
		in:  strings.NewReader(""),
		out: &bytes.Buffer{},
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "12", confirm: true}, env)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("期望传播 API 错误，实际: %v", err)
	}
}

// TestReleaseDelete_Latest 验证 selector="latest" 走 GetLatestRelease 解析 ID 后再删除。
func TestReleaseDelete_Latest(t *testing.T) {
	called := int64(0)
	var buf bytes.Buffer
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			t.Fatal("by-tag 不应被调用")
			return nil, nil
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			return &api.Release{ID: 99, TagName: "v9.9.9"}, nil
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error {
			called = id
			return nil
		},
		in:  strings.NewReader(""),
		out: &buf,
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "latest", confirm: true}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if called != 99 {
		t.Errorf("期望删除 id=99（来自 latest 解析），实际 %d", called)
	}
	if !strings.Contains(buf.String(), "tag 不会被同步删除") {
		t.Errorf("应给出 tag 提示（latest 解析后 tagName 非空）: %s", buf.String())
	}
}

// TestReleaseDelete_LatestLookupError 验证 latest 接口报错时被正确包装并阻止删除。
func TestReleaseDelete_LatestLookupError(t *testing.T) {
	deleted := false
	env := releaseDeleteEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			return nil, errors.New("no releases")
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error {
			deleted = true
			return nil
		},
		in:  strings.NewReader(""),
		out: &bytes.Buffer{},
	}
	err := runReleaseDelete(context.Background(), releaseDeleteOptions{selector: "latest", confirm: true}, env)
	if err == nil || !strings.Contains(err.Error(), "查询最新发行版失败") {
		t.Fatalf("期望传播 latest 查询错误，实际: %v", err)
	}
	if deleted {
		t.Error("查询失败时不应触发删除")
	}
}
