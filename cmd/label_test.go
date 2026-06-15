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

// newLabelTestEnv 构造带桩依赖的 label 测试环境。
func newLabelTestEnv() (labelEnv, *bytes.Buffer) {
	out := &bytes.Buffer{}
	env := labelEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out:   out,
		isTTY: func() bool { return false },
	}
	return env, out
}

// TestRunLabelListNoAuth 验证未登录时报错。
func TestRunLabelListNoAuth(t *testing.T) {
	env, _ := newLabelTestEnv()
	env.loadConfig = func() (*config.Config, error) { return &config.Config{Token: ""}, nil }

	err := runLabelList(context.Background(), labelListOptions{}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("期望未登录错误，实际: %v", err)
	}
}

// TestRunLabelListSuccess 验证标签列表正常输出。
func TestRunLabelListSuccess(t *testing.T) {
	env, out := newLabelTestEnv()
	env.listLabels = func(ctx context.Context, host, token, owner, repo string) ([]api.Label, error) {
		if owner != "owner" || repo != "repo" {
			t.Errorf("owner/repo = %s/%s, 期望 owner/repo", owner, repo)
		}
		return []api.Label{
			{ID: 1, Name: "bug", Color: "ee0701"},
			{ID: 2, Name: "feature", Color: "84b6eb"},
		}, nil
	}

	if err := runLabelList(context.Background(), labelListOptions{}, env); err != nil {
		t.Fatalf("runLabelList 返回错误: %v", err)
	}
	output := out.String()
	for _, want := range []string{"bug", "feature", "#ee0701", "owner/repo"} {
		if !strings.Contains(output, want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, output)
		}
	}
}

// TestRunLabelListEmpty 验证空标签列表的提示。
func TestRunLabelListEmpty(t *testing.T) {
	env, out := newLabelTestEnv()
	env.listLabels = func(ctx context.Context, host, token, owner, repo string) ([]api.Label, error) {
		return nil, nil
	}
	if err := runLabelList(context.Background(), labelListOptions{}, env); err != nil {
		t.Fatalf("runLabelList 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), "没有标签") {
		t.Errorf("空列表应提示，实际: %s", out.String())
	}
}

// TestRunLabelListJSON 验证 JSON 输出。
func TestRunLabelListJSON(t *testing.T) {
	env, out := newLabelTestEnv()
	env.listLabels = func(ctx context.Context, host, token, owner, repo string) ([]api.Label, error) {
		return []api.Label{{ID: 1, Name: "bug", Color: "ee0701"}}, nil
	}
	if err := runLabelList(context.Background(), labelListOptions{jsonOut: true}, env); err != nil {
		t.Fatalf("runLabelList 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), `"name": "bug"`) {
		t.Errorf("JSON 输出不符预期: %s", out.String())
	}
}

// TestRunLabelCreateSuccess 验证创建标签成功输出。
func TestRunLabelCreateSuccess(t *testing.T) {
	env, out := newLabelTestEnv()
	env.createLabel = func(ctx context.Context, host, token, owner, repo string, input *api.CreateLabelInput) (*api.Label, error) {
		if input.Name != "bug" || input.Color != "#ee0701" {
			t.Errorf("input = %+v, 不符合预期", input)
		}
		return &api.Label{ID: 9, Name: "bug", Color: "ee0701"}, nil
	}

	err := runLabelCreate(context.Background(), labelCreateOptions{name: "bug", color: "#ee0701"}, env)
	if err != nil {
		t.Fatalf("runLabelCreate 返回错误: %v", err)
	}
	output := out.String()
	for _, want := range []string{"创建成功", "bug", "#ee0701"} {
		if !strings.Contains(output, want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, output)
		}
	}
}

// TestRunLabelCreateMissingName 验证缺少名称报错。
func TestRunLabelCreateMissingName(t *testing.T) {
	env, _ := newLabelTestEnv()
	err := runLabelCreate(context.Background(), labelCreateOptions{color: "fff"}, env)
	if err == nil || !strings.Contains(err.Error(), "标签名称不能为空") {
		t.Errorf("期望名称为空错误，实际: %v", err)
	}
}

// TestRunLabelCreateMissingColor 验证缺少颜色报错。
func TestRunLabelCreateMissingColor(t *testing.T) {
	env, _ := newLabelTestEnv()
	err := runLabelCreate(context.Background(), labelCreateOptions{name: "bug"}, env)
	if err == nil || !strings.Contains(err.Error(), "color") {
		t.Errorf("期望颜色为空错误，实际: %v", err)
	}
}

// TestRunLabelCreateAPIError 验证 API 错误传播。
func TestRunLabelCreateAPIError(t *testing.T) {
	env, _ := newLabelTestEnv()
	env.createLabel = func(ctx context.Context, host, token, owner, repo string, input *api.CreateLabelInput) (*api.Label, error) {
		return nil, errors.New("boom")
	}
	err := runLabelCreate(context.Background(), labelCreateOptions{name: "bug", color: "fff"}, env)
	if err == nil || !strings.Contains(err.Error(), "创建标签失败") {
		t.Errorf("期望创建失败错误，实际: %v", err)
	}
}

// TestRunLabelDeleteWithYes 验证 --yes 跳过确认直接删除。
func TestRunLabelDeleteWithYes(t *testing.T) {
	env, out := newLabelTestEnv()
	var deleted string
	env.deleteLabel = func(ctx context.Context, host, token, owner, repo, name string) error {
		deleted = name
		return nil
	}
	err := runLabelDelete(context.Background(), labelDeleteOptions{name: "bug", confirm: true}, env)
	if err != nil {
		t.Fatalf("runLabelDelete 返回错误: %v", err)
	}
	if deleted != "bug" {
		t.Errorf("删除的标签 = %q, 期望 bug", deleted)
	}
	if !strings.Contains(out.String(), "已删除") {
		t.Errorf("输出应含删除提示，实际: %s", out.String())
	}
}

// TestRunLabelDeleteConfirmYes 验证交互确认输入 y 后删除。
func TestRunLabelDeleteConfirmYes(t *testing.T) {
	env, out := newLabelTestEnv()
	env.isTTY = func() bool { return true }
	env.in = strings.NewReader("y\n")
	var called bool
	env.deleteLabel = func(ctx context.Context, host, token, owner, repo, name string) error {
		called = true
		return nil
	}
	err := runLabelDelete(context.Background(), labelDeleteOptions{name: "bug"}, env)
	if err != nil {
		t.Fatalf("runLabelDelete 返回错误: %v", err)
	}
	if !called {
		t.Error("确认 y 后应调用删除")
	}
	_ = out
}

// TestRunLabelDeleteConfirmNo 验证交互确认输入 n 后取消。
func TestRunLabelDeleteConfirmNo(t *testing.T) {
	env, out := newLabelTestEnv()
	env.isTTY = func() bool { return true }
	env.in = strings.NewReader("n\n")
	env.deleteLabel = func(ctx context.Context, host, token, owner, repo, name string) error {
		t.Error("拒绝确认后不应调用删除")
		return nil
	}
	err := runLabelDelete(context.Background(), labelDeleteOptions{name: "bug"}, env)
	if err != nil {
		t.Fatalf("runLabelDelete 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), "已取消") {
		t.Errorf("应提示已取消，实际: %s", out.String())
	}
}

// TestRunLabelDeleteNonTTYWithoutYes 验证非交互环境缺少 --yes 报错。
func TestRunLabelDeleteNonTTYWithoutYes(t *testing.T) {
	env, _ := newLabelTestEnv()
	env.isTTY = func() bool { return false }
	err := runLabelDelete(context.Background(), labelDeleteOptions{name: "bug"}, env)
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("期望要求 --yes 的错误，实际: %v", err)
	}
}
