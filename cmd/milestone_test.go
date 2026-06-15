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

// milestoneNow 返回 milestone 测试用的固定时间。
func milestoneNow() time.Time {
	return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
}

// newMilestoneTestEnv 构造带桩依赖的 milestone 测试环境。
func newMilestoneTestEnv() (milestoneEnv, *bytes.Buffer) {
	out := &bytes.Buffer{}
	env := milestoneEnv{
		git: &fakeGitRunner{remoteURL: "https://gitee.com/owner/repo.git"},
		loadConfig: func() (*config.Config, error) {
			return &config.Config{Host: "https://gitee.com/api/v5", Token: "tok"}, nil
		},
		out:   out,
		isTTY: func() bool { return false },
		now:   milestoneNow,
	}
	return env, out
}

// TestRunMilestoneListNoAuth 验证未登录时报错。
func TestRunMilestoneListNoAuth(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	env.loadConfig = func() (*config.Config, error) { return &config.Config{Token: ""}, nil }
	err := runMilestoneList(context.Background(), milestoneListOptions{state: "open", limit: 30}, env)
	if err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Errorf("期望未登录错误，实际: %v", err)
	}
}

// TestRunMilestoneListSuccess 验证里程碑列表正常输出。
func TestRunMilestoneListSuccess(t *testing.T) {
	env, out := newMilestoneTestEnv()
	env.listMilestones = func(ctx context.Context, host, token, owner, repo string, input *api.ListMilestonesInput) ([]api.Milestone, error) {
		return []api.Milestone{
			{Number: 3, Title: "v1.0", State: "active", OpenIssues: 2, ClosedIssues: 1, DueOn: "2026-09-30"},
		}, nil
	}
	if err := runMilestoneList(context.Background(), milestoneListOptions{state: "open", limit: 30}, env); err != nil {
		t.Fatalf("runMilestoneList 返回错误: %v", err)
	}
	output := out.String()
	for _, want := range []string{"v1.0", "OPEN", "2026-09-30", "owner/repo"} {
		if !strings.Contains(output, want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, output)
		}
	}
}

// TestRunMilestoneListInvalidState 验证非法 state 报错。
func TestRunMilestoneListInvalidState(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	err := runMilestoneList(context.Background(), milestoneListOptions{state: "bogus", limit: 30}, env)
	if err == nil || !strings.Contains(err.Error(), "--state") {
		t.Errorf("期望 state 校验错误，实际: %v", err)
	}
}

// TestRunMilestoneListInvalidLimit 验证非法 limit 报错。
func TestRunMilestoneListInvalidLimit(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	err := runMilestoneList(context.Background(), milestoneListOptions{state: "open", limit: 0}, env)
	if err == nil || !strings.Contains(err.Error(), "--limit") {
		t.Errorf("期望 limit 校验错误，实际: %v", err)
	}
}

// TestRunMilestoneListEmpty 验证空列表提示。
func TestRunMilestoneListEmpty(t *testing.T) {
	env, out := newMilestoneTestEnv()
	env.listMilestones = func(ctx context.Context, host, token, owner, repo string, input *api.ListMilestonesInput) ([]api.Milestone, error) {
		return nil, nil
	}
	if err := runMilestoneList(context.Background(), milestoneListOptions{state: "open", limit: 30}, env); err != nil {
		t.Fatalf("runMilestoneList 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), "没有匹配的里程碑") {
		t.Errorf("空列表应提示，实际: %s", out.String())
	}
}

// TestRunMilestoneCreateSuccess 验证创建里程碑成功输出。
func TestRunMilestoneCreateSuccess(t *testing.T) {
	env, out := newMilestoneTestEnv()
	env.createMilestone = func(ctx context.Context, host, token, owner, repo string, input *api.CreateMilestoneInput) (*api.Milestone, error) {
		if input.Title != "v1.0" || input.DueOn != "2026-09-30" {
			t.Errorf("input = %+v, 不符合预期", input)
		}
		return &api.Milestone{Number: 3, Title: "v1.0", DueOn: "2026-09-30", Description: "首个版本"}, nil
	}
	opts := milestoneCreateOptions{title: "v1.0", dueOn: "2026-09-30", description: "首个版本"}
	if err := runMilestoneCreate(context.Background(), opts, env); err != nil {
		t.Fatalf("runMilestoneCreate 返回错误: %v", err)
	}
	output := out.String()
	for _, want := range []string{"创建成功", "v1.0", "2026-09-30", "首个版本"} {
		if !strings.Contains(output, want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, output)
		}
	}
}

// TestRunMilestoneCreateMissingTitle 验证缺少标题报错。
func TestRunMilestoneCreateMissingTitle(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	err := runMilestoneCreate(context.Background(), milestoneCreateOptions{dueOn: "2026-09-30"}, env)
	if err == nil || !strings.Contains(err.Error(), "里程碑名称不能为空") {
		t.Errorf("期望标题为空错误，实际: %v", err)
	}
}

// TestRunMilestoneCreateMissingDueOn 验证缺少截止日期报错。
func TestRunMilestoneCreateMissingDueOn(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	err := runMilestoneCreate(context.Background(), milestoneCreateOptions{title: "v1.0"}, env)
	if err == nil || !strings.Contains(err.Error(), "--due-on") {
		t.Errorf("期望截止日期为空错误，实际: %v", err)
	}
}

// TestRunMilestoneCreateInvalidDueOn 验证非法日期格式报错。
func TestRunMilestoneCreateInvalidDueOn(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	err := runMilestoneCreate(context.Background(), milestoneCreateOptions{title: "v1.0", dueOn: "2026/09/30"}, env)
	if err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Errorf("期望日期格式错误，实际: %v", err)
	}
}

// TestRunMilestoneCloseSuccess 验证关闭里程碑：先 GET 回填，再 PATCH state=closed。
func TestRunMilestoneCloseSuccess(t *testing.T) {
	env, out := newMilestoneTestEnv()
	var gotGet bool
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		gotGet = true
		if number != 3 {
			t.Errorf("number = %d, 期望 3", number)
		}
		return &api.Milestone{Number: 3, Title: "v1.0", DueOn: "2026-09-30", State: "active"}, nil
	}
	env.updateMilestone = func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error) {
		if input.State == nil || *input.State != "closed" {
			t.Errorf("state 应为 closed, 实际: %+v", input.State)
		}
		if input.Title == nil || *input.Title != "v1.0" {
			t.Errorf("title 应回填 v1.0, 实际: %+v", input.Title)
		}
		if input.DueOn == nil || *input.DueOn != "2026-09-30" {
			t.Errorf("due_on 应回填 2026-09-30, 实际: %+v", input.DueOn)
		}
		return &api.Milestone{Number: 3, Title: "v1.0", State: "closed"}, nil
	}

	if err := runMilestoneClose(context.Background(), 3, "", false, env); err != nil {
		t.Fatalf("runMilestoneClose 返回错误: %v", err)
	}
	if !gotGet {
		t.Error("close 应先 GET 现有里程碑回填必填字段")
	}
	output := out.String()
	for _, want := range []string{"已关闭", "v1.0", "CLOSED"} {
		if !strings.Contains(output, want) {
			t.Errorf("输出缺少 %q\n完整输出:\n%s", want, output)
		}
	}
}

// TestRunMilestoneCloseGetError 验证 GET 失败时报错。
func TestRunMilestoneCloseGetError(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		return nil, errors.New("not found")
	}
	err := runMilestoneClose(context.Background(), 3, "", false, env)
	if err == nil || !strings.Contains(err.Error(), "获取里程碑失败") {
		t.Errorf("期望获取失败错误，实际: %v", err)
	}
}

// TestRunMilestoneCloseUpdateError 验证 PATCH 失败时报错。
func TestRunMilestoneCloseUpdateError(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		return &api.Milestone{Number: 3, Title: "v1.0", DueOn: "2026-09-30"}, nil
	}
	env.updateMilestone = func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error) {
		return nil, errors.New("boom")
	}
	err := runMilestoneClose(context.Background(), 3, "", false, env)
	if err == nil || !strings.Contains(err.Error(), "关闭里程碑失败") {
		t.Errorf("期望关闭失败错误，实际: %v", err)
	}
}

// TestValidateDueOn 验证日期校验。
func TestValidateDueOn(t *testing.T) {
	if err := validateDueOn("2026-09-30"); err != nil {
		t.Errorf("合法日期不应报错: %v", err)
	}
	if err := validateDueOn("2026-13-40"); err == nil {
		t.Error("非法日期应报错")
	}
}

// TestRunMilestoneCloseMissingDueOn 验证里程碑无 due_on 且未提供 --due-on 时，
// 直接报错而不发送不完整的 PATCH 请求（修复评审 MAJOR 问题）。
func TestRunMilestoneCloseMissingDueOn(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		// 现有里程碑没有截止日期
		return &api.Milestone{Number: 3, Title: "v1.0", DueOn: "", State: "active"}, nil
	}
	env.updateMilestone = func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error) {
		t.Error("缺少 due_on 时不应发起 PATCH 请求")
		return nil, nil
	}

	err := runMilestoneClose(context.Background(), 3, "", false, env)
	if err == nil || !strings.Contains(err.Error(), "--due-on") {
		t.Errorf("期望提示用 --due-on 补充截止日期的错误，实际: %v", err)
	}
}

// TestRunMilestoneCloseDueOnFlag 验证里程碑无 due_on 时，用户通过 --due-on 补充后可成功关闭。
func TestRunMilestoneCloseDueOnFlag(t *testing.T) {
	env, out := newMilestoneTestEnv()
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		return &api.Milestone{Number: 3, Title: "v1.0", DueOn: "", State: "active"}, nil
	}
	env.updateMilestone = func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error) {
		if input.DueOn == nil || *input.DueOn != "2026-12-31" {
			t.Errorf("due_on 应使用用户提供的 2026-12-31, 实际: %+v", input.DueOn)
		}
		return &api.Milestone{Number: 3, Title: "v1.0", State: "closed"}, nil
	}

	if err := runMilestoneClose(context.Background(), 3, "2026-12-31", false, env); err != nil {
		t.Fatalf("runMilestoneClose 返回错误: %v", err)
	}
	if !strings.Contains(out.String(), "已关闭") {
		t.Errorf("输出应含关闭提示，实际: %s", out.String())
	}
}

// TestRunMilestoneCloseDueOnFlagOverrides 验证用户提供的 --due-on 优先于里程碑现有值。
func TestRunMilestoneCloseDueOnFlagOverrides(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		return &api.Milestone{Number: 3, Title: "v1.0", DueOn: "2026-09-30", State: "active"}, nil
	}
	env.updateMilestone = func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error) {
		if input.DueOn == nil || *input.DueOn != "2027-01-01" {
			t.Errorf("--due-on 应覆盖现有值，期望 2027-01-01, 实际: %+v", input.DueOn)
		}
		return &api.Milestone{Number: 3, Title: "v1.0", State: "closed"}, nil
	}

	if err := runMilestoneClose(context.Background(), 3, "2027-01-01", false, env); err != nil {
		t.Fatalf("runMilestoneClose 返回错误: %v", err)
	}
}

// TestRunMilestoneCloseInvalidDueOnFlag 验证 --due-on 格式非法时提前报错。
func TestRunMilestoneCloseInvalidDueOnFlag(t *testing.T) {
	env, _ := newMilestoneTestEnv()
	env.getMilestone = func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
		t.Error("--due-on 格式非法时不应发起 GET 请求")
		return nil, nil
	}
	err := runMilestoneClose(context.Background(), 3, "2026/12/31", false, env)
	if err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Errorf("期望日期格式错误，实际: %v", err)
	}
}
