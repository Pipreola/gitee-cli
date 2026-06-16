// Package cmd 定义 gitee-cli 的命令行命令树，基于 Cobra 框架。
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// newSearchCmd 创建 search 命令及其子命令。
func newSearchCmd() *cobra.Command {
	searchCmd := &cobra.Command{
		Use:   "search",
		Short: "搜索仓库、Issue 与用户",
		Long: `在 Gitee 全站范围内搜索仓库、Issue 与用户。

说明：Gitee OpenAPI v5 仅提供仓库、Issue、用户三类搜索，不提供代码内容搜索。`,
	}

	searchCmd.AddCommand(newSearchReposCmd())
	searchCmd.AddCommand(newSearchIssuesCmd())
	searchCmd.AddCommand(newSearchUsersCmd())
	return searchCmd
}

// ----------------------------------------------------------------------------
// search repos
// ----------------------------------------------------------------------------

// searchReposOptions 收集 search repos 子命令的参数。
type searchReposOptions struct {
	query    string
	owner    string
	language string
	fork     bool
	sort     string
	order    string
	limit    int
	jsonOut  bool
	noColor  bool
}

// searchReposEnv 聚合 search repos 的外部依赖，使核心流程可在测试中完全注入。
type searchReposEnv struct {
	loadConfig  func() (*config.Config, error)
	searchRepos func(ctx context.Context, host, token string, input *api.SearchRepositoriesInput) ([]api.Repository, error)
	out         io.Writer
	isTTY       func() bool
}

// defaultSearchReposEnv 返回基于真实配置 / API 的依赖集合。
func defaultSearchReposEnv() searchReposEnv {
	return searchReposEnv{
		loadConfig: config.Load,
		searchRepos: func(ctx context.Context, host, token string, input *api.SearchRepositoriesInput) ([]api.Repository, error) {
			client := api.NewClient(host, token)
			return client.SearchRepositories(ctx, input)
		},
		out:   os.Stdout,
		isTTY: stdoutIsTTY,
	}
}

// newSearchReposCmd 创建 search repos 子命令。
func newSearchReposCmd() *cobra.Command {
	opts := searchReposOptions{}

	cmd := &cobra.Command{
		Use:     "repos <query>",
		Aliases: []string{"repo", "repositories"},
		Short:   "搜索仓库",
		Long: `按关键字搜索仓库，支持按所属空间、语言、是否包含 fork 过滤。

使用 --json 输出原始 JSON 便于脚本处理。`,
		Example: `  # 搜索包含 kubernetes 的仓库
  gitee search repos kubernetes

  # 搜索指定组织下的仓库
  gitee search repos cli --owner oschina

  # 搜索 Go 语言仓库并按 star 数排序
  gitee search repos web --language Go --sort stars_count

  # 限制数量并输出 JSON
  gitee search repos cli --limit 50 --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.query = args[0]
			return runSearchRepos(context.Background(), opts, defaultSearchReposEnv())
		},
	}

	cmd.Flags().StringVar(&opts.owner, "owner", "", "筛选指定空间地址（企业/组织/个人 path）的仓库")
	cmd.Flags().StringVar(&opts.language, "language", "", "筛选指定语言的仓库")
	cmd.Flags().BoolVar(&opts.fork, "fork", false, "搜索结果包含 fork 仓库")
	cmd.Flags().StringVar(&opts.sort, "sort", "", "排序字段：last_push_at/stars_count/forks_count/watches_count")
	cmd.Flags().StringVar(&opts.order, "order", "desc", "排序方向：asc/desc")
	cmd.Flags().IntVarP(&opts.limit, "limit", "L", 30, "返回的最大数量（1-100）")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")

	return cmd
}

// runSearchRepos 执行 search repos 的核心流程。
func runSearchRepos(ctx context.Context, opts searchReposOptions, env searchReposEnv) error {
	if strings.TrimSpace(opts.query) == "" {
		return fmt.Errorf("搜索关键字不能为空")
	}
	if err := validateSearchCommon(opts.order, opts.limit); err != nil {
		return err
	}
	if opts.sort != "" {
		switch opts.sort {
		case "last_push_at", "stars_count", "forks_count", "watches_count":
		default:
			return fmt.Errorf("无效的 --sort 值 %q，仅支持 last_push_at/stars_count/forks_count/watches_count", opts.sort)
		}
	}

	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	input := &api.SearchRepositoriesInput{
		Query:    opts.query,
		Owner:    opts.owner,
		Language: opts.language,
		Fork:     opts.fork,
		Sort:     opts.sort,
		Order:    opts.order,
		PerPage:  opts.limit,
		Page:     1,
	}

	repos, err := env.searchRepos(ctx, cfg.Host, cfg.Token, input)
	if err != nil {
		return fmt.Errorf("搜索仓库失败: %w", err)
	}

	if opts.limit > 0 && len(repos) > opts.limit {
		repos = repos[:opts.limit]
	}

	if opts.jsonOut {
		return writeSearchJSON(env.out, repos)
	}
	useColor := !opts.noColor && env.isTTY()
	return writeSearchReposTable(env.out, repos, opts.query, useColor)
}

// writeSearchReposTable 以表格形式输出仓库搜索结果。
func writeSearchReposTable(w io.Writer, repos []api.Repository, query string, useColor bool) error {
	if len(repos) == 0 {
		_, err := fmt.Fprintf(w, "没有找到与 %q 匹配的仓库。\n", query)
		return err
	}

	fmt.Fprintf(w, "找到 %d 个匹配 %q 的仓库\n\n", len(repos), query)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "REPOSITORY\tLANGUAGE\tSTARS\tFORKS\tDESCRIPTION")
	for _, r := range repos {
		name := colorize(r.FullName, colorCyan, useColor)
		language := r.Language
		if language == "" {
			language = "-"
		}
		desc := truncate(strings.ReplaceAll(r.Description, "\n", " "), 50)
		if desc == "" {
			desc = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%s\n", name, language, r.StargazersCount, r.ForksCount, desc)
	}
	return tw.Flush()
}

// ----------------------------------------------------------------------------
// search issues
// ----------------------------------------------------------------------------

// searchIssuesOptions 收集 search issues 子命令的参数。
type searchIssuesOptions struct {
	query    string
	repo     string
	language string
	label    string
	state    string
	author   string
	assignee string
	sort     string
	order    string
	limit    int
	jsonOut  bool
	noColor  bool
}

// searchIssuesEnv 聚合 search issues 的外部依赖。
type searchIssuesEnv struct {
	loadConfig   func() (*config.Config, error)
	searchIssues func(ctx context.Context, host, token string, input *api.SearchIssuesInput) ([]api.Issue, error)
	out          io.Writer
	isTTY        func() bool
	now          func() time.Time
}

// defaultSearchIssuesEnv 返回基于真实依赖的环境。
func defaultSearchIssuesEnv() searchIssuesEnv {
	return searchIssuesEnv{
		loadConfig: config.Load,
		searchIssues: func(ctx context.Context, host, token string, input *api.SearchIssuesInput) ([]api.Issue, error) {
			client := api.NewClient(host, token)
			return client.SearchIssues(ctx, input)
		},
		out:   os.Stdout,
		isTTY: stdoutIsTTY,
		now:   time.Now,
	}
}

// newSearchIssuesCmd 创建 search issues 子命令。
func newSearchIssuesCmd() *cobra.Command {
	opts := searchIssuesOptions{}

	cmd := &cobra.Command{
		Use:     "issues <query>",
		Aliases: []string{"issue"},
		Short:   "搜索 Issue",
		Long: `按关键字搜索 Issue，支持按仓库、标签、状态、创建者、负责人过滤。

使用 --json 输出原始 JSON 便于脚本处理。`,
		Example: `  # 全站搜索包含 memory leak 的 Issue
  gitee search issues "memory leak"

  # 在指定仓库内搜索
  gitee search issues bug --repo oschina/git-osc

  # 搜索已关闭且带 bug 标签的 Issue
  gitee search issues crash --state closed --label bug`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.query = args[0]
			return runSearchIssues(context.Background(), opts, defaultSearchIssuesEnv())
		},
	}

	cmd.Flags().StringVar(&opts.repo, "repo", "", "筛选指定仓库（path，如 owner/repo）的 Issue")
	cmd.Flags().StringVar(&opts.language, "language", "", "筛选指定语言的 Issue")
	cmd.Flags().StringVarP(&opts.label, "label", "l", "", "筛选指定标签的 Issue")
	cmd.Flags().StringVarP(&opts.state, "state", "s", "", "筛选状态：open/closed/rejected")
	cmd.Flags().StringVarP(&opts.author, "author", "A", "", "筛选指定创建者（用户名）的 Issue")
	cmd.Flags().StringVar(&opts.assignee, "assignee", "", "筛选指定负责人（用户名）的 Issue")
	cmd.Flags().StringVar(&opts.sort, "sort", "", "排序字段：created_at/last_push_at/notes_count")
	cmd.Flags().StringVar(&opts.order, "order", "desc", "排序方向：asc/desc")
	cmd.Flags().IntVarP(&opts.limit, "limit", "L", 30, "返回的最大数量（1-100）")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")

	return cmd
}

// runSearchIssues 执行 search issues 的核心流程。
func runSearchIssues(ctx context.Context, opts searchIssuesOptions, env searchIssuesEnv) error {
	if strings.TrimSpace(opts.query) == "" {
		return fmt.Errorf("搜索关键字不能为空")
	}
	if err := validateSearchCommon(opts.order, opts.limit); err != nil {
		return err
	}
	if opts.state != "" {
		switch opts.state {
		case "open", "closed", "rejected":
		default:
			return fmt.Errorf("无效的 --state 值 %q，仅支持 open/closed/rejected", opts.state)
		}
	}
	if opts.sort != "" {
		switch opts.sort {
		case "created_at", "last_push_at", "notes_count":
		default:
			return fmt.Errorf("无效的 --sort 值 %q，仅支持 created_at/last_push_at/notes_count", opts.sort)
		}
	}

	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	input := &api.SearchIssuesInput{
		Query:    opts.query,
		Repo:     opts.repo,
		Language: opts.language,
		Label:    opts.label,
		State:    opts.state,
		Author:   opts.author,
		Assignee: opts.assignee,
		Sort:     opts.sort,
		Order:    opts.order,
		PerPage:  opts.limit,
		Page:     1,
	}

	issues, err := env.searchIssues(ctx, cfg.Host, cfg.Token, input)
	if err != nil {
		return fmt.Errorf("搜索 Issue 失败: %w", err)
	}

	if opts.limit > 0 && len(issues) > opts.limit {
		issues = issues[:opts.limit]
	}

	if opts.jsonOut {
		return writeSearchJSON(env.out, issues)
	}
	useColor := !opts.noColor && env.isTTY()
	return writeSearchIssuesTable(env.out, issues, opts.query, env.now(), useColor)
}

// writeSearchIssuesTable 以表格形式输出 Issue 搜索结果。
func writeSearchIssuesTable(w io.Writer, issues []api.Issue, query string, now time.Time, useColor bool) error {
	if len(issues) == 0 {
		_, err := fmt.Fprintf(w, "没有找到与 %q 匹配的 Issue。\n", query)
		return err
	}

	fmt.Fprintf(w, "找到 %d 个匹配 %q 的 Issue\n\n", len(issues), query)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NUMBER\tREPOSITORY\tTITLE\tSTATE\tAUTHOR\tCREATED")
	for _, issue := range issues {
		number := colorize(issue.Number, colorCyan, useColor)
		repoName := "-"
		if issue.Repository != nil && issue.Repository.FullName != "" {
			repoName = issue.Repository.FullName
		}
		title := truncate(issue.Title, 50)
		state := colorizeIssueState(issue.State, useColor)
		created := relativeTime(issue.CreatedAt, now)
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", number, repoName, title, state, issue.User.Login, created)
	}
	return tw.Flush()
}

// ----------------------------------------------------------------------------
// search users
// ----------------------------------------------------------------------------

// searchUsersOptions 收集 search users 子命令的参数。
type searchUsersOptions struct {
	query   string
	sort    string
	order   string
	limit   int
	jsonOut bool
	noColor bool
}

// searchUsersEnv 聚合 search users 的外部依赖。
type searchUsersEnv struct {
	loadConfig  func() (*config.Config, error)
	searchUsers func(ctx context.Context, host, token string, input *api.SearchUsersInput) ([]api.User, error)
	out         io.Writer
	isTTY       func() bool
}

// defaultSearchUsersEnv 返回基于真实依赖的环境。
func defaultSearchUsersEnv() searchUsersEnv {
	return searchUsersEnv{
		loadConfig: config.Load,
		searchUsers: func(ctx context.Context, host, token string, input *api.SearchUsersInput) ([]api.User, error) {
			client := api.NewClient(host, token)
			return client.SearchUsers(ctx, input)
		},
		out:   os.Stdout,
		isTTY: stdoutIsTTY,
	}
}

// newSearchUsersCmd 创建 search users 子命令。
func newSearchUsersCmd() *cobra.Command {
	opts := searchUsersOptions{}

	cmd := &cobra.Command{
		Use:     "users <query>",
		Aliases: []string{"user"},
		Short:   "搜索用户",
		Long: `按关键字搜索 Gitee 用户。

使用 --json 输出原始 JSON 便于脚本处理。`,
		Example: `  # 搜索用户名包含 zhang 的用户
  gitee search users zhang

  # 按注册时间排序
  gitee search users alice --sort joined_at --order asc`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.query = args[0]
			return runSearchUsers(context.Background(), opts, defaultSearchUsersEnv())
		},
	}

	cmd.Flags().StringVar(&opts.sort, "sort", "", "排序字段：joined_at")
	cmd.Flags().StringVar(&opts.order, "order", "desc", "排序方向：asc/desc")
	cmd.Flags().IntVarP(&opts.limit, "limit", "L", 30, "返回的最大数量（1-100）")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")

	return cmd
}

// runSearchUsers 执行 search users 的核心流程。
func runSearchUsers(ctx context.Context, opts searchUsersOptions, env searchUsersEnv) error {
	if strings.TrimSpace(opts.query) == "" {
		return fmt.Errorf("搜索关键字不能为空")
	}
	if err := validateSearchCommon(opts.order, opts.limit); err != nil {
		return err
	}
	if opts.sort != "" && opts.sort != "joined_at" {
		return fmt.Errorf("无效的 --sort 值 %q，仅支持 joined_at", opts.sort)
	}

	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	input := &api.SearchUsersInput{
		Query:   opts.query,
		Sort:    opts.sort,
		Order:   opts.order,
		PerPage: opts.limit,
		Page:    1,
	}

	users, err := env.searchUsers(ctx, cfg.Host, cfg.Token, input)
	if err != nil {
		return fmt.Errorf("搜索用户失败: %w", err)
	}

	if opts.limit > 0 && len(users) > opts.limit {
		users = users[:opts.limit]
	}

	if opts.jsonOut {
		return writeSearchJSON(env.out, users)
	}
	useColor := !opts.noColor && env.isTTY()
	return writeSearchUsersTable(env.out, users, opts.query, useColor)
}

// writeSearchUsersTable 以表格形式输出用户搜索结果。
func writeSearchUsersTable(w io.Writer, users []api.User, query string, useColor bool) error {
	if len(users) == 0 {
		_, err := fmt.Fprintf(w, "没有找到与 %q 匹配的用户。\n", query)
		return err
	}

	fmt.Fprintf(w, "找到 %d 个匹配 %q 的用户\n\n", len(users), query)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "LOGIN\tNAME\tURL")
	for _, u := range users {
		login := colorize(u.Login, colorCyan, useColor)
		name := u.Name
		if name == "" {
			name = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", login, name, u.HTMLURL)
	}
	return tw.Flush()
}

// ----------------------------------------------------------------------------
// 公共辅助
// ----------------------------------------------------------------------------

// validateSearchCommon 校验所有 search 子命令共有的 order 与 limit 参数。
func validateSearchCommon(order string, limit int) error {
	switch order {
	case "asc", "desc":
	default:
		return fmt.Errorf("无效的 --order 值 %q，仅支持 asc/desc", order)
	}
	if limit < 1 || limit > 100 {
		return fmt.Errorf("无效的 --limit 值 %d，须在 1-100 之间", limit)
	}
	return nil
}

// writeSearchJSON 以缩进 JSON 格式输出任意值，禁用 HTML 转义。
func writeSearchJSON(w io.Writer, v interface{}) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
