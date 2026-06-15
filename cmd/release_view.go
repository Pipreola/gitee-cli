package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// releaseViewOptions 收集 release view 子命令的全部参数。
type releaseViewOptions struct {
	// selector 是 view 的目标定位：可以是数值 ID、tag 名称或字面量 "latest"。
	selector string
	jsonOut  bool
	noColor  bool
}

// releaseViewEnv 聚合 release view 的外部依赖，使核心流程可在测试中完全注入。
type releaseViewEnv struct {
	git              gitRunner
	loadConfig       func() (*config.Config, error)
	getRelease       func(ctx context.Context, host, token, owner, repo string, id int64) (*api.Release, error)
	getReleaseByTag  func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error)
	getLatestRelease func(ctx context.Context, host, token, owner, repo string) (*api.Release, error)
	out              io.Writer
	isTTY            func() bool
	now              func() time.Time
}

// defaultReleaseViewEnv 返回基于真实 git / 配置 / API 的依赖集合。
func defaultReleaseViewEnv() releaseViewEnv {
	return releaseViewEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		getRelease: func(ctx context.Context, host, token, owner, repo string, id int64) (*api.Release, error) {
			client := api.NewClient(host, token)
			return client.GetRelease(ctx, owner, repo, id)
		},
		getReleaseByTag: func(ctx context.Context, host, token, owner, repo, tag string) (*api.Release, error) {
			client := api.NewClient(host, token)
			return client.GetReleaseByTag(ctx, owner, repo, tag)
		},
		getLatestRelease: func(ctx context.Context, host, token, owner, repo string) (*api.Release, error) {
			client := api.NewClient(host, token)
			return client.GetLatestRelease(ctx, owner, repo)
		},
		out:   os.Stdout,
		isTTY: stdoutIsTTY,
		now:   time.Now,
	}
}

// newReleaseViewCmd 创建 release view 子命令。
func newReleaseViewCmd() *cobra.Command {
	opts := releaseViewOptions{}

	cmd := &cobra.Command{
		Use:   "view <id|tag|latest>",
		Short: "查看发行版详情",
		Long: `查看指定发行版的详情。

定位方式：
  - 纯数字：作为发行版 ID 查询；
  - "latest"：查询最新的发行版；
  - 其他字符串：作为 tag 名称查询。`,
		Example: `  # 通过 ID 查询
  gitee release view 12345

  # 通过 tag 查询
  gitee release view v1.0.0

  # 查询最新发行版
  gitee release view latest

  # 输出 JSON
  gitee release view v1.0.0 --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.selector = args[0]
			return runReleaseView(context.Background(), opts, defaultReleaseViewEnv())
		},
	}

	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")

	return cmd
}

// runReleaseView 执行 release view 的核心流程。
func runReleaseView(ctx context.Context, opts releaseViewOptions, env releaseViewEnv) error {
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

	// 4. 根据 selector 选择 API：
	//    - "latest" 命中 latest 接口；
	//    - 纯数字命中 GetRelease（按 ID）；
	//    - 其它一律按 tag 查询。
	var rel *api.Release
	switch {
	case strings.EqualFold(selector, "latest"):
		rel, err = env.getLatestRelease(ctx, cfg.Host, cfg.Token, owner, repo)
	default:
		if id, parseErr := strconv.ParseInt(selector, 10, 64); parseErr == nil && id > 0 {
			rel, err = env.getRelease(ctx, cfg.Host, cfg.Token, owner, repo, id)
		} else {
			rel, err = env.getReleaseByTag(ctx, cfg.Host, cfg.Token, owner, repo, selector)
		}
	}
	if err != nil {
		return fmt.Errorf("查询发行版详情失败: %w", err)
	}

	// 5. 输出
	if opts.jsonOut {
		return writeReleaseViewJSON(env.out, rel)
	}
	useColor := !opts.noColor && env.isTTY()
	return writeReleaseView(env.out, rel, env.now(), useColor)
}

// writeReleaseViewJSON 以 JSON 格式输出发行版详情。
func writeReleaseViewJSON(w io.Writer, rel *api.Release) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(rel)
}

// writeReleaseView 以人类可读格式输出发行版详情，风格对齐 gh/glab。
func writeReleaseView(w io.Writer, rel *api.Release, now time.Time, useColor bool) error {
	// 标题：tag 名称 + 标题
	fmt.Fprintf(w, "%s %s\n", colorize(rel.TagName, colorCyan, useColor), rel.Name)

	// 状态栏
	releaseType := colorize("RELEASE", colorGreen, useColor)
	if rel.Prerelease {
		releaseType = colorize("PRE-RELEASE", colorYellow, useColor)
	}
	created := relativeTime(rel.CreatedAt, now)
	author := "-"
	if rel.Author.Login != "" {
		author = rel.Author.Login
	}
	fmt.Fprintf(w, "%s • %s 发布于 %s\n", releaseType, author, created)

	// 分隔线
	fmt.Fprintln(w, strings.Repeat("-", 80))

	// 描述
	body := strings.TrimSpace(rel.Body)
	if body == "" {
		fmt.Fprintln(w, colorize("(无描述)", colorGray, useColor))
	} else {
		fmt.Fprintln(w, body)
	}

	// 元信息
	fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintf(tw, "ID:\t%d\n", rel.ID)
	if rel.TargetCommitish != "" {
		fmt.Fprintf(tw, "目标分支/Commit:\t%s\n", rel.TargetCommitish)
	}
	fmt.Fprintf(tw, "附件数:\t%d\n", len(rel.Assets))
	fmt.Fprintf(tw, "创建时间:\t%s\n", rel.CreatedAt)
	if err := tw.Flush(); err != nil {
		return err
	}

	// 附件列表
	if len(rel.Assets) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%s (%d):\n", colorize("附件", colorCyan, useColor), len(rel.Assets))
		for _, asset := range rel.Assets {
			fmt.Fprintf(w, "  - %s  %s\n", asset.Name, asset.BrowserDownloadURL)
		}
	}

	return nil
}
