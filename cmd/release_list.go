package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// releaseListOptions 收集 release list 子命令的全部参数。
type releaseListOptions struct {
	limit     int
	direction string
	jsonOut   bool
	noColor   bool
}

// releaseListEnv 聚合 release list 的外部依赖，使核心流程可在测试中完全注入。
type releaseListEnv struct {
	git          gitRunner
	loadConfig   func() (*config.Config, error)
	listReleases func(ctx context.Context, host, token, owner, repo string, input *api.ListReleasesInput) ([]api.Release, error)
	out          io.Writer
	isTTY        func() bool
	now          func() time.Time
}

// defaultReleaseListEnv 返回基于真实 git / 配置 / API 的依赖集合。
func defaultReleaseListEnv() releaseListEnv {
	return releaseListEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		listReleases: func(ctx context.Context, host, token, owner, repo string, input *api.ListReleasesInput) ([]api.Release, error) {
			client := api.NewClient(host, token)
			return client.ListReleases(ctx, owner, repo, input)
		},
		out:   os.Stdout,
		isTTY: stdoutIsTTY,
		now:   time.Now,
	}
}

// newReleaseListCmd 创建 release list 子命令。
func newReleaseListCmd() *cobra.Command {
	opts := releaseListOptions{}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "列出仓库发行版",
		Long: `列出当前仓库的发行版列表。

默认按创建时间倒序返回。使用 --json 输出原始 JSON 便于脚本处理。`,
		Example: `  # 列出当前仓库所有发行版（最近 30 条）
  gitee release list

  # 限制数量并输出 JSON
  gitee release list --limit 50 --json

  # 按时间正序排序
  gitee release list --direction asc`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReleaseList(context.Background(), opts, defaultReleaseListEnv())
		},
	}

	cmd.Flags().IntVarP(&opts.limit, "limit", "L", 30, "返回的最大发行版数量（1-100）")
	cmd.Flags().StringVar(&opts.direction, "direction", "desc", "排序方向：asc/desc")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")

	return cmd
}

// runReleaseList 执行 release list 的核心流程。
func runReleaseList(ctx context.Context, opts releaseListOptions, env releaseListEnv) error {
	// 1. 校验参数
	if err := validateReleaseListOptions(&opts); err != nil {
		return err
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

	// 4. 构造 API 请求
	input := &api.ListReleasesInput{
		PerPage:   opts.limit,
		Page:      1,
		Direction: opts.direction,
	}

	// 5. 调用 API
	releases, err := env.listReleases(ctx, cfg.Host, cfg.Token, owner, repo, input)
	if err != nil {
		return fmt.Errorf("查询发行版列表失败: %w", err)
	}

	// 6. 限制数量
	if opts.limit > 0 && len(releases) > opts.limit {
		releases = releases[:opts.limit]
	}

	// 7. 输出
	if opts.jsonOut {
		return writeReleaseListJSON(env.out, releases)
	}
	useColor := !opts.noColor && env.isTTY()
	return writeReleaseListTable(env.out, releases, owner, repo, env.now(), useColor)
}

// validateReleaseListOptions 校验 release list 的输入参数。
func validateReleaseListOptions(opts *releaseListOptions) error {
	switch opts.direction {
	case "asc", "desc":
	default:
		return fmt.Errorf("无效的 --direction 值 %q，仅支持 asc/desc", opts.direction)
	}
	if opts.limit < 1 || opts.limit > 100 {
		return fmt.Errorf("无效的 --limit 值 %d，须在 1-100 之间", opts.limit)
	}
	return nil
}

// writeReleaseListJSON 以 JSON 格式输出发行版列表。
func writeReleaseListJSON(w io.Writer, releases []api.Release) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(releases)
}

// writeReleaseListTable 以表格形式输出发行版列表，风格对齐 gh/glab。
func writeReleaseListTable(w io.Writer, releases []api.Release, owner, repo string, now time.Time, useColor bool) error {
	if len(releases) == 0 {
		_, err := fmt.Fprintf(w, "%s/%s 中没有发行版。\n", owner, repo)
		return err
	}

	fmt.Fprintf(w, "Showing %d %s in %s/%s\n\n", len(releases), pluralize(len(releases), "release", "releases"), owner, repo)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "TAG\tTITLE\tTYPE\tASSETS\tAUTHOR\tCREATED")

	for _, rel := range releases {
		tag := colorize(rel.TagName, colorCyan, useColor)
		title := truncate(rel.Name, 50)
		releaseType := colorize("RELEASE", colorGreen, useColor)
		if rel.Prerelease {
			releaseType = colorize("PRE-RELEASE", colorYellow, useColor)
		}
		assets := fmt.Sprintf("%d", len(rel.Assets))
		author := "-"
		if rel.Author.Login != "" {
			author = rel.Author.Login
		}
		created := relativeTime(rel.CreatedAt, now)

		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", tag, title, releaseType, assets, author, created)
	}
	return tw.Flush()
}
