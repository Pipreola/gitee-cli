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

// newReleaseGitFake 返回一个已配置 origin 的 fakeGitRunner。
func newReleaseGitFake() *fakeGitRunner {
	return &fakeGitRunner{remoteURL: "https://gitee.com/testowner/testrepo.git"}
}

func TestReleaseList_NoAuth(t *testing.T) {
	env := releaseListEnv{
		git: newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Token: ""}, nil
		},
		out:   &bytes.Buffer{},
		isTTY: func() bool { return false },
		now:   time.Now,
	}

	err := runReleaseList(context.Background(), releaseListOptions{limit: 30, direction: "desc"}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("期望未登录错误，实际: %v", err)
	}
}

func TestReleaseList_InvalidLimit(t *testing.T) {
	env := releaseListEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
		now:        time.Now,
	}
	err := runReleaseList(context.Background(), releaseListOptions{limit: 0, direction: "desc"}, env)
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("期望 limit 错误，实际: %v", err)
	}
}

func TestReleaseList_InvalidDirection(t *testing.T) {
	env := releaseListEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		out:        &bytes.Buffer{},
		isTTY:      func() bool { return false },
		now:        time.Now,
	}
	err := runReleaseList(context.Background(), releaseListOptions{limit: 30, direction: "weird"}, env)
	if err == nil || !strings.Contains(err.Error(), "direction") {
		t.Fatalf("期望 direction 错误，实际: %v", err)
	}
}

func TestReleaseList_TableOutput(t *testing.T) {
	releases := []api.Release{
		{
			ID:         101,
			TagName:    "v1.0.0",
			Name:       "首发",
			Prerelease: false,
			Author:     api.User{Login: "alice"},
			Assets:     []api.ReleaseAsset{{Name: "a.zip"}},
			CreatedAt:  "2024-01-01T10:00:00+08:00",
		},
		{
			ID:         102,
			TagName:    "v1.1.0-rc1",
			Name:       "RC",
			Prerelease: true,
			Author:     api.User{Login: "bob"},
			CreatedAt:  "2024-01-02T10:00:00+08:00",
		},
	}

	var buf bytes.Buffer
	env := releaseListEnv{
		git: newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Token: "tk", Host: "https://gitee.com/api/v5"}, nil
		},
		listReleases: func(ctx context.Context, host, token, owner, repo string, input *api.ListReleasesInput) ([]api.Release, error) {
			if owner != "testowner" || repo != "testrepo" {
				t.Fatalf("意外的 owner/repo: %s/%s", owner, repo)
			}
			if input.PerPage != 30 || input.Direction != "desc" {
				t.Fatalf("意外的 input: %+v", input)
			}
			return releases, nil
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   func() time.Time { return time.Date(2024, 1, 10, 0, 0, 0, 0, time.UTC) },
	}

	err := runReleaseList(context.Background(), releaseListOptions{limit: 30, direction: "desc"}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}

	out := buf.String()
	for _, want := range []string{"v1.0.0", "首发", "RELEASE", "alice", "v1.1.0-rc1", "PRE-RELEASE", "bob"} {
		if !strings.Contains(out, want) {
			t.Errorf("输出缺少 %q\n实际: %s", want, out)
		}
	}
}

func TestReleaseList_Empty(t *testing.T) {
	var buf bytes.Buffer
	env := releaseListEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		listReleases: func(ctx context.Context, host, token, owner, repo string, input *api.ListReleasesInput) ([]api.Release, error) {
			return nil, nil
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   time.Now,
	}

	err := runReleaseList(context.Background(), releaseListOptions{limit: 30, direction: "desc"}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if !strings.Contains(buf.String(), "没有发行版") {
		t.Errorf("空列表应给出友好提示，实际: %s", buf.String())
	}
}

func TestReleaseList_JSON(t *testing.T) {
	var buf bytes.Buffer
	env := releaseListEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		listReleases: func(ctx context.Context, host, token, owner, repo string, input *api.ListReleasesInput) ([]api.Release, error) {
			return []api.Release{{ID: 9, TagName: "v0.1", Name: "x", CreatedAt: "2024-01-01T00:00:00Z"}}, nil
		},
		out:   &buf,
		isTTY: func() bool { return false },
		now:   time.Now,
	}

	err := runReleaseList(context.Background(), releaseListOptions{limit: 30, direction: "desc", jsonOut: true}, env)
	if err != nil {
		t.Fatalf("意外错误: %v", err)
	}
	if !strings.Contains(buf.String(), `"tag_name": "v0.1"`) {
		t.Errorf("JSON 输出未含 tag_name: %s", buf.String())
	}
}

func TestReleaseList_APIError(t *testing.T) {
	env := releaseListEnv{
		git:        newReleaseGitFake(),
		loadConfig: func() (*config.Config, error) { return &config.Config{Token: "tk"}, nil },
		listReleases: func(ctx context.Context, host, token, owner, repo string, input *api.ListReleasesInput) ([]api.Release, error) {
			return nil, errors.New("boom")
		},
		out:   &bytes.Buffer{},
		isTTY: func() bool { return false },
		now:   time.Now,
	}

	err := runReleaseList(context.Background(), releaseListOptions{limit: 30, direction: "desc"}, env)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("期望传播 API 错误，实际: %v", err)
	}
}
