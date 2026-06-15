// Package cmd 定义 browse 命令，用于在浏览器中打开仓库、PR 或 Issue 页面。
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

// newBrowseCmd 创建 browse 命令。
func newBrowseCmd() *cobra.Command {
	var (
		repo   bool
		pr     string
		issue  string
		commit string
	)

	cmd := &cobra.Command{
		Use:   "browse",
		Short: "在浏览器中打开 Gitee 页面",
		Long: `在浏览器中打开当前仓库、PR 或 Issue 的页面。

默认打开当前仓库的主页。可以使用选项指定要打开的具体内容：
- --repo: 明确打开仓库主页
- --pr <number>: 打开指定编号的 PR
- --issue <number>: 打开指定编号的 Issue
- --commit <sha>: 打开指定提交的页面`,
		Example: `  # 打开当前仓库主页
  gitee browse

  # 打开指定 PR
  gitee browse --pr 123

  # 打开指定 Issue
  gitee browse --issue 456

  # 打开指定提交
  gitee browse --commit abc123`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := browseOptions{
				repo:   repo,
				pr:     pr,
				issue:  issue,
				commit: commit,
			}
			return runBrowse(context.Background(), opts, defaultBrowseEnv())
		},
	}

	cmd.Flags().BoolVarP(&repo, "repo", "r", false, "打开仓库主页")
	cmd.Flags().StringVarP(&pr, "pr", "p", "", "打开指定 PR (编号)")
	cmd.Flags().StringVarP(&issue, "issue", "i", "", "打开指定 Issue (编号)")
	cmd.Flags().StringVarP(&commit, "commit", "c", "", "打开指定提交 (SHA)")

	return cmd
}

// browseOptions 收集 browse 命令的参数。
type browseOptions struct {
	repo   bool
	pr     string
	issue  string
	commit string
}

// browseEnv 聚合 browse 命令的外部依赖。
type browseEnv struct {
	git         gitRunner
	loadConfig  func() (*config.Config, error)
	getPR       func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error)
	getIssue    func(ctx context.Context, host, token, owner, repo, number string) (*api.Issue, error)
	openBrowser func(url string) error
	out         io.Writer
}

// defaultBrowseEnv 返回基于真实依赖的环境。
func defaultBrowseEnv() browseEnv {
	return browseEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		getPR: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.PullRequest, error) {
			client := api.NewClient(host, token)
			return client.GetPullRequest(ctx, owner, repo, number)
		},
		getIssue: func(ctx context.Context, host, token, owner, repo, number string) (*api.Issue, error) {
			client := api.NewClient(host, token)
			return client.GetIssue(ctx, owner, repo, number)
		},
		openBrowser: openBrowser,
		out:         os.Stdout,
	}
}

// runBrowse 执行 browse 命令的核心逻辑。
func runBrowse(ctx context.Context, opts browseOptions, env browseEnv) error {
	// 检查互斥选项
	optCount := 0
	if opts.repo {
		optCount++
	}
	if opts.pr != "" {
		optCount++
	}
	if opts.issue != "" {
		optCount++
	}
	if opts.commit != "" {
		optCount++
	}
	if optCount > 1 {
		return fmt.Errorf("只能指定一个选项: --repo, --pr, --issue 或 --commit")
	}

	// 加载配置
	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	// 获取当前仓库信息
	owner, repoName, err := getCurrentRepo(env.git)
	if err != nil {
		return fmt.Errorf("获取仓库信息失败: %w", err)
	}

	// 从 API base URL 派生 Web base URL，再拼接仓库路径
	webHost := apiHostToWebHost(cfg.Host)
	baseURL := fmt.Sprintf("%s/%s/%s", webHost, owner, repoName)

	var targetURL string

	switch {
	case opts.pr != "":
		// 验证 PR 编号
		prNum, err := strconv.ParseInt(opts.pr, 10, 64)
		if err != nil {
			return fmt.Errorf("无效的 PR 编号: %s", opts.pr)
		}
		// 验证 PR 是否存在
		_, err = env.getPR(ctx, cfg.Host, cfg.Token, owner, repoName, prNum)
		if err != nil {
			return fmt.Errorf("获取 PR 信息失败: %w", err)
		}
		targetURL = fmt.Sprintf("%s/pulls/%d", baseURL, prNum)

	case opts.issue != "":
		// 验证 Issue 编号
		issueNum, err := strconv.ParseInt(opts.issue, 10, 64)
		if err != nil {
			return fmt.Errorf("无效的 Issue 编号: %s", opts.issue)
		}
		// 验证 Issue 是否存在
		_, err = env.getIssue(ctx, cfg.Host, cfg.Token, owner, repoName, opts.issue)
		if err != nil {
			return fmt.Errorf("获取 Issue 信息失败: %w", err)
		}
		targetURL = fmt.Sprintf("%s/issues/%d", baseURL, issueNum)

	case opts.commit != "":
		// 验证提交 SHA 格式（至少 7 个字符）
		if len(opts.commit) < 7 {
			return fmt.Errorf("无效的提交 SHA: %s (至少 7 个字符)", opts.commit)
		}
		targetURL = fmt.Sprintf("%s/commit/%s", baseURL, opts.commit)

	default:
		// 默认打开仓库主页
		targetURL = baseURL
	}

	// 打开浏览器
	if err := env.openBrowser(targetURL); err != nil {
		return fmt.Errorf("无法打开浏览器: %w", err)
	}

	fmt.Fprintf(env.out, "已在浏览器中打开 %s\n", targetURL)
	return nil
}

// apiHostToWebHost 将 Gitee API base URL 转换为 Web 站点 base URL。
// 例如 https://gitee.com/api/v5 -> https://gitee.com。
// 同时确保结果带有协议前缀，并去掉末尾斜杠。
func apiHostToWebHost(apiHost string) string {
	host := strings.TrimSpace(apiHost)
	if host == "" {
		return "https://gitee.com"
	}
	// 补充协议前缀
	if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		host = "https://" + host
	}
	// 去掉末尾斜杠后再处理 /api/v5 后缀
	host = strings.TrimRight(host, "/")
	host = strings.TrimSuffix(host, "/api/v5")
	return strings.TrimRight(host, "/")
}
