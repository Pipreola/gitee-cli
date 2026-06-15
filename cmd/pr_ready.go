package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// newPRReadyCmd 创建 pr ready 子命令：将草稿 PR 转为正式 PR。
func newPRReadyCmd() *cobra.Command {
	var undo bool

	cmd := &cobra.Command{
		Use:   "ready <number>",
		Short: "将草稿 Pull Request 转为正式 PR",
		Long: `将一个草稿（draft）Pull Request 标记为可评审的正式 PR。

转换前会校验 PR 状态：仅 open 状态的 PR 可以转换；如果 PR 已经是正式 PR，
则无需重复操作。使用 --undo 可将正式 PR 转回草稿。`,
		Example: `  # 将草稿 PR #123 转为正式 PR
  gitee pr ready 123

  # 将正式 PR #123 转回草稿
  gitee pr ready 123 --undo`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			number, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || number <= 0 {
				return fmt.Errorf("无效的 PR 编号 %q，必须是正整数", args[0])
			}
			opts := prReadyOptions{
				number: number,
				undo:   undo,
			}
			return runPRReady(context.Background(), opts, defaultPRReadyEnv())
		},
	}

	cmd.Flags().BoolVar(&undo, "undo", false, "反向操作：将正式 PR 转回草稿")

	return cmd
}

// prReadyOptions 收集 pr ready 子命令的参数。
type prReadyOptions struct {
	number int64
	undo   bool
}

// prReadyEnv 聚合 pr ready 的外部依赖，使核心流程可在测试中完全注入。
type prReadyEnv struct {
	git        gitRunner
	loadConfig func() (*config.Config, error)
	getPR      func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error)
	setDraft   func(ctx context.Context, host, token, owner, repo string, number int64, draft bool) (*api.PullRequest, error)
	out        io.Writer
}

// defaultPRReadyEnv 返回基于真实依赖的环境。
func defaultPRReadyEnv() prReadyEnv {
	return prReadyEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			client := api.NewClient(host, token)
			return client.GetPullRequest(ctx, owner, repo, number)
		},
		setDraft: func(ctx context.Context, host, token, owner, repo string, number int64, draft bool) (*api.PullRequest, error) {
			client := api.NewClient(host, token)
			return client.SetPullRequestDraft(ctx, owner, repo, number, draft)
		},
		out: os.Stdout,
	}
}

// runPRReady 执行 pr ready 的核心流程。
func runPRReady(ctx context.Context, opts prReadyOptions, env prReadyEnv) error {
	// 1. 加载配置，检查认证状态
	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	// 2. 获取当前仓库信息
	owner, repo, err := getCurrentRepo(env.git)
	if err != nil {
		return fmt.Errorf("获取仓库信息失败: %w", err)
	}

	// 3. 获取 PR 详情，校验状态
	pr, err := env.getPR(ctx, cfg.Host, cfg.Token, owner, repo, opts.number)
	if err != nil {
		return fmt.Errorf("获取 PR 详情失败: %w", err)
	}

	// 4. 仅允许操作 open 状态的 PR
	if pr.State != "open" {
		return fmt.Errorf("PR #%d 状态为 %s，只能转换状态为 open 的 PR", pr.Number, pr.State)
	}

	// 5. 目标草稿状态：ready 即 draft=false，--undo 即 draft=true
	targetDraft := opts.undo

	// 6. 幂等校验：当前状态已符合目标，无需调用 API
	if pr.Draft == targetDraft {
		if targetDraft {
			fmt.Fprintf(env.out, "PR #%d 已经是草稿状态，无需操作\n", pr.Number)
		} else {
			fmt.Fprintf(env.out, "PR #%d 已经是正式 PR，无需操作\n", pr.Number)
		}
		return nil
	}

	// 7. 调用 API 更新草稿状态
	updated, err := env.setDraft(ctx, cfg.Host, cfg.Token, owner, repo, opts.number, targetDraft)
	if err != nil {
		return fmt.Errorf("更新 PR 草稿状态失败: %w", err)
	}

	// 8. 输出成功信息
	if targetDraft {
		fmt.Fprintf(env.out, "✅ PR #%d 已转为草稿\n", updated.Number)
	} else {
		fmt.Fprintf(env.out, "✅ PR #%d 已转为正式 PR\n", updated.Number)
	}
	fmt.Fprintf(env.out, "   标题: %s\n", updated.Title)
	fmt.Fprintf(env.out, "   链接: %s\n", updated.HTMLURL)

	return nil
}
