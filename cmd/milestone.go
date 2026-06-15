// Package cmd: gitee milestone 命令族 —— 仓库里程碑管理。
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

// milestoneEnv 聚合 milestone 命令族的外部依赖，使核心流程可在测试中完全注入。
type milestoneEnv struct {
	git             gitRunner
	loadConfig      func() (*config.Config, error)
	listMilestones  func(ctx context.Context, host, token, owner, repo string, input *api.ListMilestonesInput) ([]api.Milestone, error)
	createMilestone func(ctx context.Context, host, token, owner, repo string, input *api.CreateMilestoneInput) (*api.Milestone, error)
	getMilestone    func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error)
	updateMilestone func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error)
	out             io.Writer
	isTTY           func() bool
	now             func() time.Time
}

// defaultMilestoneEnv 返回基于真实 git / 配置 / API 的依赖集合。
func defaultMilestoneEnv() milestoneEnv {
	return milestoneEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		listMilestones: func(ctx context.Context, host, token, owner, repo string, input *api.ListMilestonesInput) ([]api.Milestone, error) {
			return api.NewClient(host, token).ListMilestones(ctx, owner, repo, input)
		},
		createMilestone: func(ctx context.Context, host, token, owner, repo string, input *api.CreateMilestoneInput) (*api.Milestone, error) {
			return api.NewClient(host, token).CreateMilestone(ctx, owner, repo, input)
		},
		getMilestone: func(ctx context.Context, host, token, owner, repo string, number int64) (*api.Milestone, error) {
			return api.NewClient(host, token).GetMilestone(ctx, owner, repo, number)
		},
		updateMilestone: func(ctx context.Context, host, token, owner, repo string, number int64, input *api.UpdateMilestoneInput) (*api.Milestone, error) {
			return api.NewClient(host, token).UpdateMilestone(ctx, owner, repo, number, input)
		},
		out:   os.Stdout,
		isTTY: stdoutIsTTY,
		now:   time.Now,
	}
}

// newMilestoneCmd 创建 milestone 父命令。
func newMilestoneCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "milestone <command>",
		Aliases: []string{"ms"},
		Short:   "管理仓库里程碑",
		Long:    "管理 Gitee 仓库的里程碑（Milestone），支持列出、创建、关闭。",
	}
	cmd.AddCommand(newMilestoneListCmd())
	cmd.AddCommand(newMilestoneCreateCmd())
	cmd.AddCommand(newMilestoneCloseCmd())
	return cmd
}

// milestoneListOptions 收集 milestone list 子命令的全部参数。
type milestoneListOptions struct {
	state     string
	sort      string
	direction string
	limit     int
	jsonOut   bool
	noColor   bool
}

// newMilestoneListCmd 创建 milestone list 子命令。
func newMilestoneListCmd() *cobra.Command {
	opts := milestoneListOptions{}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "列出仓库里程碑",
		Long: `列出当前仓库的里程碑。

默认仅显示开放（open）状态的里程碑。使用 --json 输出原始 JSON。`,
		Example: `  # 列出开放里程碑
  gitee milestone list

  # 列出已关闭的里程碑
  gitee milestone list --state closed

  # 按截止日期倒序，输出 JSON
  gitee milestone list --sort due_on --direction desc --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMilestoneList(context.Background(), opts, defaultMilestoneEnv())
		},
	}

	cmd.Flags().StringVarP(&opts.state, "state", "s", "open", "状态过滤：open/closed/all")
	cmd.Flags().StringVar(&opts.sort, "sort", "", "排序字段：due_on")
	cmd.Flags().StringVar(&opts.direction, "direction", "", "排序方向：asc/desc")
	cmd.Flags().IntVarP(&opts.limit, "limit", "L", 30, "返回的最大数量（1-100）")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")

	return cmd
}

// runMilestoneList 执行 milestone list 的核心流程。
func runMilestoneList(ctx context.Context, opts milestoneListOptions, env milestoneEnv) error {
	if err := validateMilestoneListOptions(&opts); err != nil {
		return err
	}

	cfg, owner, repo, err := loadAuthAndRepo(env.loadConfig, env.git)
	if err != nil {
		return err
	}

	input := &api.ListMilestonesInput{
		State:     opts.state,
		Sort:      opts.sort,
		Direction: opts.direction,
		PerPage:   opts.limit,
		Page:      1,
	}

	milestones, err := env.listMilestones(ctx, cfg.Host, cfg.Token, owner, repo, input)
	if err != nil {
		return fmt.Errorf("查询里程碑列表失败: %w", err)
	}

	if opts.limit > 0 && len(milestones) > opts.limit {
		milestones = milestones[:opts.limit]
	}

	if opts.jsonOut {
		enc := json.NewEncoder(env.out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(milestones)
	}

	useColor := !opts.noColor && env.isTTY()
	return writeMilestoneListTable(env.out, milestones, owner, repo, env.now(), useColor)
}

// validateMilestoneListOptions 校验 milestone list 的输入参数。
func validateMilestoneListOptions(opts *milestoneListOptions) error {
	switch opts.state {
	case "open", "closed", "all":
	default:
		return fmt.Errorf("无效的 --state 值 %q，仅支持 open/closed/all", opts.state)
	}
	if opts.sort != "" && opts.sort != "due_on" {
		return fmt.Errorf("无效的 --sort 值 %q，仅支持 due_on", opts.sort)
	}
	if opts.direction != "" {
		switch opts.direction {
		case "asc", "desc":
		default:
			return fmt.Errorf("无效的 --direction 值 %q，仅支持 asc/desc", opts.direction)
		}
	}
	if opts.limit < 1 || opts.limit > 100 {
		return fmt.Errorf("无效的 --limit 值 %d，须在 1-100 之间", opts.limit)
	}
	return nil
}

// writeMilestoneListTable 以表格形式输出里程碑列表。
func writeMilestoneListTable(w io.Writer, milestones []api.Milestone, owner, repo string, now time.Time, useColor bool) error {
	if len(milestones) == 0 {
		_, err := fmt.Fprintf(w, "%s/%s 中没有匹配的里程碑。\n", owner, repo)
		return err
	}

	fmt.Fprintf(w, "Showing %d %s in %s/%s\n\n", len(milestones), pluralize(len(milestones), "milestone", "milestones"), owner, repo)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NUMBER\tTITLE\tSTATE\tOPEN\tCLOSED\tDUE")
	for _, m := range milestones {
		number := colorize(strconv.FormatInt(m.Number, 10), colorCyan, useColor)
		title := truncate(m.Title, 50)
		state := colorizeMilestoneState(m.State, useColor)
		due := m.DueOn
		if due == "" {
			due = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%s\n", number, title, state, m.OpenIssues, m.ClosedIssues, due)
	}
	return tw.Flush()
}

// colorizeMilestoneState 为里程碑状态着色：open/active=绿，closed=红。
func colorizeMilestoneState(state string, useColor bool) string {
	switch strings.ToLower(state) {
	case "open", "active":
		return colorize("OPEN", colorGreen, useColor)
	case "closed":
		return colorize("CLOSED", colorRed, useColor)
	default:
		return colorize(strings.ToUpper(state), colorGray, useColor)
	}
}

// milestoneCreateOptions 收集 milestone create 子命令的全部参数。
type milestoneCreateOptions struct {
	// title 是里程碑名称（必填，也可通过位置参数传入）。
	title string
	// dueOn 是截止日期（必填，格式 YYYY-MM-DD）。
	dueOn string
	// description 是里程碑描述（可选）。
	description string
	// jsonOut 标记是否以 JSON 输出结果。
	jsonOut bool
}

// newMilestoneCreateCmd 创建 milestone create 子命令。
func newMilestoneCreateCmd() *cobra.Command {
	opts := milestoneCreateOptions{}

	cmd := &cobra.Command{
		Use:   "create [title]",
		Short: "创建仓库里程碑",
		Long: `在当前仓库中创建一个里程碑。

里程碑名称可通过位置参数或 --title 指定。
截止日期（--due-on）为必填，格式 YYYY-MM-DD。`,
		Example: `  # 创建里程碑
  gitee milestone create "v1.0" --due-on 2026-09-30

  # 附带描述
  gitee milestone create --title "v1.0" --due-on 2026-09-30 --description "首个正式版本"`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				opts.title = args[0]
			}
			return runMilestoneCreate(context.Background(), opts, defaultMilestoneEnv())
		},
	}

	cmd.Flags().StringVarP(&opts.title, "title", "t", "", "里程碑名称（必填，也可通过位置参数传入）")
	cmd.Flags().StringVarP(&opts.dueOn, "due-on", "d", "", "截止日期，格式 YYYY-MM-DD（必填）")
	cmd.Flags().StringVar(&opts.description, "description", "", "里程碑描述")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")

	return cmd
}

// runMilestoneCreate 执行 milestone create 的核心流程。
func runMilestoneCreate(ctx context.Context, opts milestoneCreateOptions, env milestoneEnv) error {
	if opts.title == "" {
		return fmt.Errorf("里程碑名称不能为空，请通过位置参数或 --title 指定")
	}
	if opts.dueOn == "" {
		return fmt.Errorf("--due-on 是必填参数（格式 YYYY-MM-DD）")
	}
	if err := validateDueOn(opts.dueOn); err != nil {
		return err
	}

	cfg, owner, repo, err := loadAuthAndRepo(env.loadConfig, env.git)
	if err != nil {
		return err
	}

	m, err := env.createMilestone(ctx, cfg.Host, cfg.Token, owner, repo, &api.CreateMilestoneInput{
		Title:       opts.title,
		DueOn:       opts.dueOn,
		Description: opts.description,
	})
	if err != nil {
		return fmt.Errorf("创建里程碑失败: %w", err)
	}

	if opts.jsonOut {
		return writeJSONValue(env.out, m)
	}

	fmt.Fprintf(env.out, "✅ 里程碑创建成功！\n")
	fmt.Fprintf(env.out, "   编号: %d\n", m.Number)
	fmt.Fprintf(env.out, "   名称: %s\n", m.Title)
	if m.DueOn != "" {
		fmt.Fprintf(env.out, "   截止: %s\n", m.DueOn)
	}
	if m.Description != "" {
		fmt.Fprintf(env.out, "   描述: %s\n", m.Description)
	}
	return nil
}

// validateDueOn 校验截止日期格式为 YYYY-MM-DD。
func validateDueOn(s string) error {
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(s)); err != nil {
		return fmt.Errorf("无效的 --due-on 值 %q，格式应为 YYYY-MM-DD", s)
	}
	return nil
}

// newMilestoneCloseCmd 创建 milestone close 子命令。
func newMilestoneCloseCmd() *cobra.Command {
	var jsonOut bool
	var dueOn string

	cmd := &cobra.Command{
		Use:   "close <number>",
		Short: "关闭里程碑",
		Long: `关闭指定编号的里程碑（将状态置为 closed）。

注意：Gitee 的更新里程碑接口要求 title 与 due_on 必填，因此关闭前会先获取
现有里程碑回填这两个字段。如果该里程碑从未设置截止日期（due_on 为空），
则必须通过 --due-on 显式提供一个截止日期（格式 YYYY-MM-DD），否则命令会报错
而非把不完整的请求发送给服务端。

操作后会回显里程碑的新状态。`,
		Example: `  # 关闭里程碑 #3
  gitee milestone close 3

  # 关闭无截止日期的里程碑时补充 due_on
  gitee milestone close 3 --due-on 2026-09-30`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			number, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || number <= 0 {
				return fmt.Errorf("无效的里程碑编号 %q，必须是正整数", args[0])
			}
			return runMilestoneClose(context.Background(), number, dueOn, jsonOut, defaultMilestoneEnv())
		},
	}

	cmd.Flags().StringVarP(&dueOn, "due-on", "d", "", "截止日期，格式 YYYY-MM-DD（仅在里程碑原本没有截止日期时需要）")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "输出 JSON 格式")
	return cmd
}

// runMilestoneClose 执行 milestone close 的核心流程：将状态更新为 closed。
//
// 注意：Gitee 的 PATCH milestone 接口要求 title 与 due_on 必填，因此这里先
// GET 现有里程碑回填这两个字段，再连同 state=closed 一起提交。
//
// 截止日期处理策略（修复评审 MAJOR 问题）：
//   - 若用户通过 --due-on 显式提供，则校验格式后优先使用；
//   - 否则回填里程碑现有的 due_on；
//   - 若两者都没有（里程碑从未设置截止日期），直接返回清晰错误，提示用户用
//     --due-on 补充，而不是把缺失必填字段的不完整请求发送给服务端。
func runMilestoneClose(ctx context.Context, number int64, dueOn string, jsonOut bool, env milestoneEnv) error {
	// 提前校验用户提供的 due_on 格式，避免无意义的网络请求。
	if dueOn != "" {
		if err := validateDueOn(dueOn); err != nil {
			return err
		}
	}

	cfg, owner, repo, err := loadAuthAndRepo(env.loadConfig, env.git)
	if err != nil {
		return err
	}

	// 1. 先获取现有里程碑，回填 title / due_on（PATCH 接口要求二者必填）。
	cur, err := env.getMilestone(ctx, cfg.Host, cfg.Token, owner, repo, number)
	if err != nil {
		return fmt.Errorf("获取里程碑失败: %w", err)
	}

	// 2. 确定最终 due_on：用户显式值优先，其次回填现有值。
	effectiveDueOn := dueOn
	if effectiveDueOn == "" {
		effectiveDueOn = cur.DueOn
	}
	if effectiveDueOn == "" {
		return fmt.Errorf("里程碑 #%d 没有截止日期，关闭操作要求 due_on 必填；请通过 --due-on YYYY-MM-DD 补充", number)
	}

	// 3. 提交 state=closed，并以确定后的值回填必填字段。
	state := "closed"
	input := &api.UpdateMilestoneInput{
		State: &state,
		Title: &cur.Title,
		DueOn: &effectiveDueOn,
	}

	m, err := env.updateMilestone(ctx, cfg.Host, cfg.Token, owner, repo, number, input)
	if err != nil {
		return fmt.Errorf("关闭里程碑失败: %w", err)
	}

	if jsonOut {
		return writeJSONValue(env.out, m)
	}

	fmt.Fprintf(env.out, "✅ 里程碑 #%d 已关闭\n", m.Number)
	fmt.Fprintf(env.out, "   名称: %s\n", m.Title)
	fmt.Fprintf(env.out, "   状态: %s\n", strings.ToUpper(m.State))
	return nil
}
