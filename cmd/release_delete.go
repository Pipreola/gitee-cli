package cmd

import (
	"bufio"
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

// releaseDeleteOptions 收集 release delete 子命令的全部参数。
type releaseDeleteOptions struct {
	// selector 是 delete 的目标定位：可以是数值 ID、tag 名称或字面量 "latest"。
	selector string
	confirm  bool
}

// releaseDeleteEnv 聚合 release delete 的外部依赖，使核心流程可在测试中完全注入。
type releaseDeleteEnv struct {
	git              gitRunner
	loadConfig       func() (*config.Config, error)
	getReleaseByTag  func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error)
	getLatestRelease func(ctx context.Context, host, token, owner, repo string) (*api.Release, error)
	deleteRelease    func(ctx context.Context, host, token, owner, repo string, id int64) error
	in               io.Reader
	out              io.Writer
}

// defaultReleaseDeleteEnv 返回基于真实 git / 配置 / API 的依赖集合。
func defaultReleaseDeleteEnv() releaseDeleteEnv {
	return releaseDeleteEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			client := api.NewClient(host, token)
			return client.GetReleaseByTag(ctx, owner, repo, tag)
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			client := api.NewClient(host, token)
			return client.GetLatestRelease(ctx, owner, repo)
		},
		deleteRelease: func(ctx context.Context, host, token, owner, repo string, id int64) error {
			client := api.NewClient(host, token)
			return client.DeleteRelease(ctx, owner, repo, id)
		},
		in:  os.Stdin,
		out: os.Stdout,
	}
}

// newReleaseDeleteCmd 创建 release delete 子命令。
func newReleaseDeleteCmd() *cobra.Command {
	opts := releaseDeleteOptions{}

	cmd := &cobra.Command{
		Use:   "delete <id|tag|latest>",
		Short: "删除发行版",
		Long: `删除指定的发行版。

定位方式：
  - 纯数字：作为发行版 ID 删除；
  - "latest"：删除最新发行版（先查询 ID 再删除）；
  - 其他字符串：作为 tag 名称查询 ID 后删除。

注意：删除操作不会移除关联的 Git tag。请使用 --yes 跳过确认提示。`,
		Example: `  # 通过 ID 删除（带交互确认）
  gitee release delete 12345

  # 通过 tag 删除并跳过确认
  gitee release delete v1.0.0 --yes

  # 删除最新发行版
  gitee release delete latest`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.selector = args[0]
			return runReleaseDelete(context.Background(), opts, defaultReleaseDeleteEnv())
		},
	}

	cmd.Flags().BoolVarP(&opts.confirm, "yes", "y", false, "跳过删除确认")

	return cmd
}

// runReleaseDelete 执行 release delete 的核心流程。
func runReleaseDelete(ctx context.Context, opts releaseDeleteOptions, env releaseDeleteEnv) error {
	// 1. 校验参数
	selector := strings.TrimSpace(opts.selector)
	if selector == "" {
		return fmt.Errorf("发行版定位不能为空")
	}

	// 2. 加载配置，检查认证
	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	// 3. 解析当前仓库
	owner, repo, err := getCurrentRepo(env.git)
	if err != nil {
		return fmt.Errorf("获取仓库信息失败: %w", err)
	}

	// 4. 解析定位：
	//    - "latest" 走 latest 接口取得 ID；
	//    - 纯数字直接作为 ID；
	//    - 否则按 tag 查询，再使用查到的 ID 删除（Gitee v5 删除接口仅支持 ID）。
	var (
		id      int64
		tagName string
	)
	switch {
	case strings.EqualFold(selector, "latest"):
		rel, err := env.getLatestRelease(ctx, cfg.Host, cfg.Token, owner, repo)
		if err != nil {
			return fmt.Errorf("查询最新发行版失败: %w", err)
		}
		id = rel.ID
		tagName = rel.TagName
	default:
		if parsed, parseErr := strconv.ParseInt(selector, 10, 64); parseErr == nil && parsed > 0 {
			id = parsed
		} else {
			rel, err := env.getReleaseByTag(ctx, cfg.Host, cfg.Token, owner, repo, selector)
			if err != nil {
				return fmt.Errorf("通过 tag %q 查询发行版失败: %w", selector, err)
			}
			id = rel.ID
			tagName = rel.TagName
		}
	}

	// 5. 删除前确认
	if !opts.confirm {
		label := fmt.Sprintf("ID=%d", id)
		if tagName != "" {
			label = fmt.Sprintf("ID=%d (tag=%s)", id, tagName)
		}
		fmt.Fprintf(env.out, "确认删除发行版 %s 吗？该操作不可撤销 [y/N]: ", label)
		reader := bufio.NewReader(env.in)
		line, _ := reader.ReadString('\n')
		ans := strings.ToLower(strings.TrimSpace(line))
		if ans != "y" && ans != "yes" {
			fmt.Fprintln(env.out, "已取消。")
			return nil
		}
	}

	// 6. 调用 API
	if err := env.deleteRelease(ctx, cfg.Host, cfg.Token, owner, repo, id); err != nil {
		return fmt.Errorf("删除发行版失败: %w", err)
	}

	fmt.Fprintf(env.out, "✅ 发行版已删除（ID=%d）。\n", id)
	if tagName != "" {
		fmt.Fprintln(env.out, "提示：关联的 Git tag 不会被同步删除。")
	}
	return nil
}
