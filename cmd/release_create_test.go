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

func TestReleaseCreate_NoAuth(t *testing.T) {
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: ""}, nil },
		readFile:   func(p string) ([]byte, error) { return nil, errors.New("nope") },
		in:         strings.NewReader(""),
		out:        &bytes.Buffer{},
	}
	err := runReleaseCreate(context.Background(), releaseCreateOptions{tag: "v1.0", target: "main", title: "x", notes: "y"}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("期望未登录错误，实际: %v", err)
	}
}

func TestReleaseCreate_Success(t *testing.T) {
	var captured *api.CreateReleaseInput
	var buf bytes.Buffer
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			captured = input
			return &api.Release{ID: 9, TagName: input.TagName, Name: input.Name, TargetCommitish: input.TargetCommitish, Prerelease: input.Prerelease}, nil
		},
		readFile: func(p string) ([]byte, error) { return nil, errors.New("not used") },
		in:       strings.NewReader(""),
		out:      &buf,
	}
	opts := releaseCreateOptions{tag: "v1.0.0", target: "master", title: "首发", notes: "更新内容", prerelease: true}
	if err := runReleaseCreate(context.Background(), opts, env); err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if captured == nil {
		t.Fatalf("createRelease 未被调用")
	}
	if captured.TagName != "v1.0.0" || captured.Name != "首发" || captured.Body != "更新内容" || captured.TargetCommitish != "master" || !captured.Prerelease {
		t.Errorf("请求体不符合预期: %+v", captured)
	}
	out := buf.String()
	if !strings.Contains(out, "✅") || !strings.Contains(out, "v1.0.0") {
		t.Errorf("成功输出缺失关键信息: %s", out)
	}
}

func TestReleaseCreate_TitleDefaultsToTag(t *testing.T) {
	var captured *api.CreateReleaseInput
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			captured = input
			return &api.Release{ID: 9, TagName: input.TagName, Name: input.Name}, nil
		},
		readFile: func(p string) ([]byte, error) { return nil, errors.New("not used") },
		in:       strings.NewReader(""),
		out:      &bytes.Buffer{},
	}
	// 未提供 title 时应使用 tag 作为标题
	opts := releaseCreateOptions{tag: "v0.2", target: "main", notes: "x"}
	if err := runReleaseCreate(context.Background(), opts, env); err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if captured.Name != "v0.2" {
		t.Errorf("期望标题默认为 tag(v0.2)，实际 %q", captured.Name)
	}
}

func TestReleaseCreate_NotesFromFile(t *testing.T) {
	var captured *api.CreateReleaseInput
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			captured = input
			return &api.Release{ID: 9, TagName: input.TagName, Name: input.Name}, nil
		},
		readFile: func(p string) ([]byte, error) {
			if p != "CHANGELOG.md" {
				t.Fatalf("期望读 CHANGELOG.md，实际 %q", p)
			}
			return []byte("# 1.0\n- bug fixes"), nil
		},
		in:  strings.NewReader(""),
		out: &bytes.Buffer{},
	}
	opts := releaseCreateOptions{tag: "v1.0", target: "main", title: "1.0", notesFile: "CHANGELOG.md"}
	if err := runReleaseCreate(context.Background(), opts, env); err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if !strings.Contains(captured.Body, "bug fixes") {
		t.Errorf("说明应来自文件，实际 %q", captured.Body)
	}
}

func TestReleaseCreate_ReadFileError(t *testing.T) {
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			t.Fatal("API 不应被调用")
			return nil, nil
		},
		readFile: func(p string) ([]byte, error) { return nil, errors.New("file not found") },
		in:       strings.NewReader(""),
		out:      &bytes.Buffer{},
	}
	opts := releaseCreateOptions{tag: "v1.0", target: "main", title: "1.0", notesFile: "missing.md"}
	err := runReleaseCreate(context.Background(), opts, env)
	if err == nil || !strings.Contains(err.Error(), "读取文件") {
		t.Fatalf("期望读文件错误，实际: %v", err)
	}
}

func TestReleaseCreate_InteractivePrompts(t *testing.T) {
	var captured *api.CreateReleaseInput
	var buf bytes.Buffer
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			captured = input
			return &api.Release{ID: 1, TagName: input.TagName, Name: input.Name}, nil
		},
		readFile: func(p string) ([]byte, error) { return nil, errors.New("not used") },
		// 三次输入：tag、target、notes
		in:  strings.NewReader("v0.5\nmain\n手动说明\n"),
		out: &buf,
	}
	if err := runReleaseCreate(context.Background(), releaseCreateOptions{}, env); err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if captured.TagName != "v0.5" || captured.TargetCommitish != "main" || captured.Body != "手动说明" {
		t.Errorf("交互式输入未正确填入: %+v", captured)
	}
}

func TestReleaseCreate_APIError(t *testing.T) {
	env := releaseCreateEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			return nil, errors.New("api boom")
		},
		readFile: func(p string) ([]byte, error) { return nil, nil },
		in:       strings.NewReader(""),
		out:      &bytes.Buffer{},
	}
	err := runReleaseCreate(context.Background(), releaseCreateOptions{tag: "v1", target: "m", title: "t", notes: "n"}, env)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("期望传播 API 错误，实际: %v", err)
	}
}
