package cmd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

func TestReleaseView_NoAuth(t *testing.T) {
	env := releaseViewEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: ""}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
		now:        time.Now,
	}
	err := runReleaseView(context.Background(), releaseViewOptions{selector: "v1.0.0"}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("期望未登录错误，实际: %v", err)
	}
}

func TestReleaseView_EmptySelector(t *testing.T) {
	env := releaseViewEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
		now:        time.Now,
	}
	err := runReleaseView(context.Background(), releaseViewOptions{selector: "  "}, env)
	if err == nil {
		t.Fatalf("期望空 selector 错误，实际无错")
	}
}

func TestReleaseView_ByID(t *testing.T) {
	var buf bytes.Buffer
	calls := []string{}
	env := releaseViewEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getRelease: func(ctx context.Context, host, token, owner, repo string, id int64) (*api.Release, error) {
			calls = append(calls, "id")
			if id != 12345 {
				t.Fatalf("期望 id=12345，实际 %d", id)
			}
			return &api.Release{ID: 12345, TagName: "v1.0.0", Name: "首发", Body: "更新内容", CreatedAt: "2024-01-01T00:00:00Z"}, nil
		},
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			calls = append(calls, "tag")
			return nil, errors.New("不应被调用")
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			calls = append(calls, "latest")
			return nil, errors.New("不应被调用")
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   func() time.Time { return time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC) },
	}

	err := runReleaseView(context.Background(), releaseViewOptions{selector: "12345"}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if len(calls) != 1 || calls[0] != "id" {
		t.Errorf("期望命中 getRelease，实际调用: %v", calls)
	}
	if !strings.Contains(buf.String(), "v1.0.0") || !strings.Contains(buf.String(), "首发") {
		t.Errorf("输出缺少 tag/标题: %s", buf.String())
	}
}

func TestReleaseView_ByTag(t *testing.T) {
	var buf bytes.Buffer
	calls := []string{}
	env := releaseViewEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getRelease: func(ctx context.Context, host, token, owner, repo string, id int64) (*api.Release, error) {
			calls = append(calls, "id")
			return nil, errors.New("不应被调用")
		},
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			calls = append(calls, "tag")
			if tag != "v1.0.0" {
				t.Fatalf("期望 tag=v1.0.0，实际 %q", tag)
			}
			return &api.Release{ID: 1, TagName: "v1.0.0", Name: "首发", CreatedAt: "2024-01-01T00:00:00Z"}, nil
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			calls = append(calls, "latest")
			return nil, errors.New("不应被调用")
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   func() time.Time { return time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC) },
	}
	err := runReleaseView(context.Background(), releaseViewOptions{selector: "v1.0.0"}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if len(calls) != 1 || calls[0] != "tag" {
		t.Errorf("期望命中 getReleaseByTag，实际调用: %v", calls)
	}
}

func TestReleaseView_Latest(t *testing.T) {
	var buf bytes.Buffer
	calls := []string{}
	env := releaseViewEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getRelease: func(ctx context.Context, host, token, owner, repo string, id int64) (*api.Release, error) {
			calls = append(calls, "id")
			return nil, errors.New("不应被调用")
		},
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			calls = append(calls, "tag")
			return nil, errors.New("不应被调用")
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			calls = append(calls, "latest")
			return &api.Release{ID: 9, TagName: "v9.9.9", Name: "Latest", Prerelease: true, CreatedAt: "2024-01-01T00:00:00Z"}, nil
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   func() time.Time { return time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC) },
	}
	err := runReleaseView(context.Background(), releaseViewOptions{selector: "latest"}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if len(calls) != 1 || calls[0] != "latest" {
		t.Errorf("期望命中 getLatestRelease，实际调用: %v", calls)
	}
	if !strings.Contains(buf.String(), "PRE-RELEASE") {
		t.Errorf("预发布版本应显示 PRE-RELEASE 标签: %s", buf.String())
	}
}

func TestReleaseView_JSON(t *testing.T) {
	var buf bytes.Buffer
	env := releaseViewEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			return &api.Release{ID: 1, TagName: "v1.0.0", Name: "首发", Assets: []api.ReleaseAsset{{Name: "a.zip", BrowserDownloadURL: "https://x"}}}, nil
		},
		getRelease: func(ctx context.Context, host, token, owner, repo string, id int64) (*api.Release, error) {
			return nil, errors.New("不应被调用")
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			return nil, errors.New("不应被调用")
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   time.Now,
	}
	err := runReleaseView(context.Background(), releaseViewOptions{selector: "v1.0.0", jsonOut: true}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if !strings.Contains(buf.String(), `"tag_name": "v1.0.0"`) {
		t.Errorf("JSON 输出缺少 tag_name: %s", buf.String())
	}
}
